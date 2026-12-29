package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const (
	// gitCredentialNameMaxLength is the length of the column Octopus stores the name in. Octopus has no friendly
	// refusal for a longer name: SQL Server answers that the value would be truncated.
	gitCredentialNameMaxLength = 200
	// gitCredentialDescriptionMaxLength is Constants.DescriptionMaxLength on the server.
	gitCredentialDescriptionMaxLength = 10240
	// gitCredentialUsernamePasswordType is the only credential type this resource manages.
	gitCredentialUsernamePasswordType = "UsernamePassword"
)

// gitCredentialNameValidator refuses while planning what Octopus refuses, mis-stores, or stores under a different
// spelling while applying: a blank name, a name Octopus trims, and a name the column cannot hold.
type gitCredentialNameValidator struct{}

var _ validator.String = gitCredentialNameValidator{}

func (gitCredentialNameValidator) Description(context.Context) string {
	return "must not be blank, must not begin or end with white space, and must be at most 200 characters"
}

func (v gitCredentialNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCredentialNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := gitCredentialNameProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Git credential name",
			fmt.Sprintf("Attribute %s %s, got: %+q", req.Path, problem, value))
	}
}

func gitCredentialNameProblem(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "must not be blank. Octopus answers `The Name field is required.`"
	case name != strings.TrimSpace(name):
		return "must not begin or end with white space, because Octopus trims the name when it stores it and the trimmed name does not match the configuration"
	case utf16Length(name) > gitCredentialNameMaxLength:
		return fmt.Sprintf("must be %d characters or fewer, because Octopus stores the name in a column of that length and refuses a longer one with a database error", gitCredentialNameMaxLength)
	}
	return ""
}

// gitCredentialDescriptionValidator refuses while planning what Octopus refuses or stores under a different
// spelling: a description Octopus trims, and one longer than Octopus accepts.
type gitCredentialDescriptionValidator struct{}

var _ validator.String = gitCredentialDescriptionValidator{}

func (gitCredentialDescriptionValidator) Description(context.Context) string {
	return "must not begin or end with white space, and must be at most 10240 characters"
}

func (v gitCredentialDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCredentialDescriptionValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := gitCredentialDescriptionProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Git credential description",
			fmt.Sprintf("Attribute %s %s, got: %+q", req.Path, problem, value))
	}
}

func gitCredentialDescriptionProblem(description string) string {
	switch {
	case description != strings.TrimSpace(description):
		return "must not begin or end with white space, because Octopus trims the description when it stores it and the trimmed description does not match the configuration"
	case utf16Length(description) > gitCredentialDescriptionMaxLength:
		return fmt.Sprintf("must be %d characters or fewer, because Octopus refuses a longer description", gitCredentialDescriptionMaxLength)
	}
	return ""
}

// gitCredentialSpaceIDValidator refuses a blank space ID. Octopus creates the credential in the space the provider
// connects with, so the planned blank value never matches what the API answers.
type gitCredentialSpaceIDValidator struct{}

var _ validator.String = gitCredentialSpaceIDValidator{}

func (gitCredentialSpaceIDValidator) Description(context.Context) string {
	return "must not be blank. Leave the attribute out to use the space the provider connects with"
}

func (v gitCredentialSpaceIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCredentialSpaceIDValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Git credential space ID",
			fmt.Sprintf("Attribute %s must not be blank, got: %+q. Leave the attribute out to use the space the provider connects with", req.Path, req.ConfigValue.ValueString()))
	}
}

// gitCredentialUsernameValidator refuses a username Octopus refuses. Octopus stores the username exactly as it is
// written, so a padded username is allowed and round-trips.
type gitCredentialUsernameValidator struct{}

var _ validator.String = gitCredentialUsernameValidator{}

func (gitCredentialUsernameValidator) Description(context.Context) string {
	return "must not be blank"
}

func (v gitCredentialUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCredentialUsernameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := gitCredentialUsernameProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Git credential username",
			fmt.Sprintf("Attribute %s %s, got: %+q", req.Path, problem, value))
	}
}

func gitCredentialUsernameProblem(username string) string {
	if strings.TrimSpace(username) == "" {
		return "must not be blank. Octopus answers `The Username field is required.`"
	}
	return ""
}

// gitCredentialTypeValidator refuses a type this resource does not manage. The attribute is never sent to Octopus,
// so a type this resource does not manage would be silently ignored and a username and password credential would
// be created instead.
type gitCredentialTypeValidator struct{}

var _ validator.String = gitCredentialTypeValidator{}

func (gitCredentialTypeValidator) Description(context.Context) string {
	return fmt.Sprintf("must be %s, the only credential type this resource manages", gitCredentialUsernamePasswordType)
}

func (v gitCredentialTypeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCredentialTypeValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := gitCredentialTypeProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Git credential type",
			fmt.Sprintf("Attribute %s %s", req.Path, problem))
	}
}

func gitCredentialTypeProblem(credentialType string) string {
	if credentialType == "" || credentialType == gitCredentialUsernamePasswordType {
		return ""
	}
	if strings.EqualFold(credentialType, "SshKey") {
		return "must be UsernamePassword, because this resource manages username and password credentials only and would silently create one instead of an SSH key credential. Manage an SSH key credential with octopusdeploy_ssh_key_git_credential"
	}
	return fmt.Sprintf("must be %s, the only credential type this resource manages, got: %+q", gitCredentialUsernamePasswordType, credentialType)
}

// scpGitRemoteURL is the scp form GitRemoteUrl.TryCreate on the server recognises, `user@host:path`.
var scpGitRemoteURL = regexp.MustCompile(`^[a-zA-Z0-9._-]+@([^:]+):(.+)$`)

// gitCredentialRepositoryURLValidator refuses while planning what Octopus refuses while applying: a blank entry, an
// entry Octopus trims, a wildcard anywhere but the end, and a text that is not a Git remote URL.
type gitCredentialRepositoryURLValidator struct{}

var _ validator.String = gitCredentialRepositoryURLValidator{}

func (gitCredentialRepositoryURLValidator) Description(context.Context) string {
	return "must be a valid Git remote URL, in the scp form user@host:path or as an absolute URI, and the '*' wildcard may only appear at the end"
}

func (v gitCredentialRepositoryURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCredentialRepositoryURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := gitCredentialRepositoryURLProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid allowed repository URL",
			fmt.Sprintf("Attribute %s %s, got: %+q", req.Path, problem, value))
	}
}

func gitCredentialRepositoryURLProblem(repositoryURL string) string {
	switch {
	case strings.TrimSpace(repositoryURL) == "":
		return "must not be blank. Octopus answers `Allowed repository URLs cannot be blank.`"
	case repositoryURL != strings.TrimSpace(repositoryURL):
		return "must not begin or end with white space, because Octopus trims each entry when it stores it and the trimmed entry does not match the configuration"
	}

	// Octopus strips one trailing '*' and then refuses any that is left.
	withoutWildcard := strings.TrimSuffix(repositoryURL, "*")
	if strings.Contains(withoutWildcard, "*") {
		return "must not contain the '*' wildcard character except at the end, which is the only place Octopus allows it"
	}

	if !isGitRemoteURL(withoutWildcard) {
		return fmt.Sprintf("must be a valid Git remote URL, because Octopus answers `Repository URL must be a valid Git Uri: %s`", withoutWildcard)
	}
	return ""
}

// isGitRemoteURL follows what GitRemoteUrl.TryCreate accepts: the scp form, or any absolute URI, because every
// scheme the server does not name specifically is stored as a generic Git URL.
func isGitRemoteURL(value string) bool {
	if scpGitRemoteURL.MatchString(value) {
		return true
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.IsAbs()
}

// GitCredentialRestrictionsProblem refuses the two shapes of repository restrictions Octopus cannot store: an
// enabled restriction with an empty allow list, and a disabled restriction that still names repositories, because
// Octopus discards the list when the restriction is disabled and the configuration can never converge.
func GitCredentialRestrictionsProblem(enabled bool, allowedRepositoryCount int) string {
	switch {
	case enabled && allowedRepositoryCount == 0:
		return "repository restrictions cannot be enabled with an empty allowed_repositories list. Octopus answers `Url allow list cannot be empty.` Name at least one repository, or set `enabled` to false"
	case !enabled && allowedRepositoryCount > 0:
		return "Octopus discards allowed_repositories when the restrictions are disabled, so naming repositories while `enabled` is false can never converge. Set `enabled` to true, or empty the list"
	}
	return ""
}

// sshKeyGitCredentialRepositoryURLValidator refuses while planning what the SSH key validator on the server
// refuses: anything that is not an ssh:// URI or an SCP-style user@host:path URL (an https:// or ftp:// entry
// would be stored by the generic validator but rejected by Octopus), plus the shared blank, padding and
// wildcard rules.
type sshKeyGitCredentialRepositoryURLValidator struct{}

var _ validator.String = sshKeyGitCredentialRepositoryURLValidator{}

func (sshKeyGitCredentialRepositoryURLValidator) Description(context.Context) string {
	return "must be an ssh:// URI or an SCP-style user@host:path URL, and the '*' wildcard may only appear at the end"
}

func (v sshKeyGitCredentialRepositoryURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v sshKeyGitCredentialRepositoryURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := sshKeyGitCredentialRepositoryURLProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid allowed repository URL",
			fmt.Sprintf("Attribute %s %s, got: %+q", req.Path, problem, value))
	}
}

func sshKeyGitCredentialRepositoryURLProblem(repositoryURL string) string {
	switch {
	case strings.TrimSpace(repositoryURL) == "":
		return "must not be blank. Octopus answers `Allowed repository URLs cannot be blank.`"
	case repositoryURL != strings.TrimSpace(repositoryURL):
		return "must not begin or end with white space, because Octopus trims each entry when it stores it and the trimmed entry does not match the configuration"
	}

	withoutWildcard := strings.TrimSuffix(repositoryURL, "*")
	if strings.Contains(withoutWildcard, "*") {
		return "must not contain the '*' wildcard character except at the end, which is the only place Octopus allows it"
	}

	if scpGitRemoteURL.MatchString(withoutWildcard) {
		return ""
	}
	if parsed, err := url.Parse(withoutWildcard); err == nil && parsed.Scheme == "ssh" && parsed.Host != "" {
		return ""
	}
	return "must be either an ssh:// or SCP-style URL, because Octopus answers `The repository URL '...' must be either an ssh:// or SCP-style URL.` for an SSH key credential"
}

// utf16Length counts the UTF-16 code units, which is what SQL Server counts in an nvarchar column.
func utf16Length(value string) int {
	return len(utf16.Encode([]rune(value)))
}
