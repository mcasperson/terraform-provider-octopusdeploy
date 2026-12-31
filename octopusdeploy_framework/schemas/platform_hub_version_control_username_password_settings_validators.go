package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// platformHubVersionControlURLValidator refuses a blank URL and one Octopus cannot parse as a
// URI. Measured on 2027.0.13669: a padded URL is stored verbatim and round-trips, and the
// `git@host:path` and relative `/path` forms are accepted, so only blank and unparseable
// values are refused here.
type platformHubVersionControlURLValidator struct{}

var _ validator.String = platformHubVersionControlURLValidator{}

func (platformHubVersionControlURLValidator) Description(context.Context) string {
	return "must not be blank and must be parseable as a URI"
}

func (platformHubVersionControlURLValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlURLValidator{}.Description(ctx)
}

func (platformHubVersionControlURLValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control URL",
			fmt.Sprintf("Attribute %s must not be blank. Octopus answers `The Url field is required.`", req.Path))
		return
	}
	if !platformHubVersionControlURLParses(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control URL",
			fmt.Sprintf("Attribute %s %q must be parseable as a URI. Octopus answers `Url must be a valid Uri.`", req.Path, value))
	}
}

func platformHubVersionControlURLParses(value string) bool {
	trimmed := strings.TrimSpace(value)
	if strings.Contains(trimmed, "@") && strings.Contains(trimmed, ":") {
		// scp-like git@host:path form.
		if at := strings.LastIndex(trimmed, "@"); at > 0 && strings.Contains(trimmed[at+1:], ":") {
			return true
		}
	}
	parsed, err := url.Parse(trimmed)
	return err == nil && (parsed.IsAbs() || strings.HasPrefix(trimmed, "/"))
}

// platformHubVersionControlDefaultBranchValidator refuses what Octopus refuses while applying:
// a blank branch and any branch name containing whitespace (which covers padded names, since
// Octopus refuses surrounding whitespace rather than trimming it).
type platformHubVersionControlDefaultBranchValidator struct{}

var _ validator.String = platformHubVersionControlDefaultBranchValidator{}

func (platformHubVersionControlDefaultBranchValidator) Description(context.Context) string {
	return "must not be blank and must not contain whitespace"
}

func (platformHubVersionControlDefaultBranchValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlDefaultBranchValidator{}.Description(ctx)
}

func (platformHubVersionControlDefaultBranchValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control default branch",
			fmt.Sprintf("Attribute %s must not be blank. Octopus answers `The DefaultBranch field is required.`", req.Path))
		return
	}
	if strings.ContainsFunc(value, unicode.IsSpace) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control default branch",
			fmt.Sprintf("Attribute %s %q is not a valid branch name. Octopus answers `'%s' is not a valid branch name.`", req.Path, value, value))
	}
}

// platformHubVersionControlBasePathValidator refuses a blank base path, which Octopus refuses
// while applying. Padded values are stored verbatim and round-trip.
type platformHubVersionControlBasePathValidator struct{}

var _ validator.String = platformHubVersionControlBasePathValidator{}

func (platformHubVersionControlBasePathValidator) Description(context.Context) string {
	return "must not be blank"
}

func (platformHubVersionControlBasePathValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlBasePathValidator{}.Description(ctx)
}

func (platformHubVersionControlBasePathValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control base path",
			fmt.Sprintf("Attribute %s must not be blank. Octopus answers `The BasePath field is required.`", req.Path))
	}
}

// platformHubVersionControlUsernameValidator refuses a blank username. Measured on
// 2027.0.13669: a padded username is stored verbatim and round-trips.
type platformHubVersionControlUsernameValidator struct{}

var _ validator.String = platformHubVersionControlUsernameValidator{}

func (platformHubVersionControlUsernameValidator) Description(context.Context) string {
	return "must not be blank"
}

func (platformHubVersionControlUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlUsernameValidator{}.Description(ctx)
}

func (platformHubVersionControlUsernameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control username",
			fmt.Sprintf("Attribute %s must not be blank. Octopus answers `Authentication details must be provided.`", req.Path))
	}
}

// platformHubVersionControlPasswordValidator refuses an empty password. Measured on
// 2027.0.13669: any PUT with an empty password fails with `Authentication details must be
// provided.`, even when the URL and username are unchanged, because the password is sent
// with HasValue=false.
type platformHubVersionControlPasswordValidator struct{}

var _ validator.String = platformHubVersionControlPasswordValidator{}

func (platformHubVersionControlPasswordValidator) Description(context.Context) string {
	return "must not be empty"
}

func (platformHubVersionControlPasswordValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlPasswordValidator{}.Description(ctx)
}

func (platformHubVersionControlPasswordValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub version control password",
			fmt.Sprintf("Attribute %s must not be empty. Octopus answers `Authentication details must be provided.` for any write with no password", req.Path))
	}
}

// platformHubVersionControlGitCredentialIDValidator refuses a blank or padded ID and any ID
// that is not the canonical `GitCredentials-<number>` form. Measured on 2027.0.13669: Octopus
// stores a padded, lower-case or wrong-prefix ID verbatim and answers it back, leaving the
// settings pointing at a credential that can never resolve, so only the canonical form is
// accepted here. Existence is not checked: a credential created in the same apply does not
// exist yet at plan time, and Octopus accepts nonexistent IDs (an Octopus defect).
type platformHubVersionControlGitCredentialIDValidator struct{}

var _ validator.String = platformHubVersionControlGitCredentialIDValidator{}
var platformHubVersionControlGitCredentialIDPattern = regexp.MustCompile(`^GitCredentials-[0-9]+$`)

func (platformHubVersionControlGitCredentialIDValidator) Description(context.Context) string {
	return "must be a Platform Hub Git credential ID of the form `GitCredentials-<number>`"
}

func (platformHubVersionControlGitCredentialIDValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlGitCredentialIDValidator{}.Description(ctx)
}

func (platformHubVersionControlGitCredentialIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub Git credential ID",
			fmt.Sprintf("Attribute %s must not be blank. Octopus answers `Authentication details must be provided.`", req.Path))
		return
	}
	if !platformHubVersionControlGitCredentialIDPattern.MatchString(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub Git credential ID",
			fmt.Sprintf("Attribute %s %q must be of the form `GitCredentials-<number>`. Octopus stores padded, lower-case or wrong-prefix IDs verbatim, leaving a reference that can never resolve", req.Path, value))
	}
}

// platformHubVersionControlGitHubConnectionIDValidator refuses a blank or padded ID and any ID
// that is not the canonical `GitHubAppConnections-<number>` form. Measured on 2027.0.13669:
// Octopus stores a padded, lower-case, non-numeric or wrong-prefix ID verbatim and answers it
// back, leaving the settings pointing at a connection that can never resolve; only a blank ID
// 400s (`Value cannot be null. (Parameter 'gitHubAppConnectionId')`). Existence is not checked:
// Octopus accepts nonexistent IDs, and a connection may be created in the same apply.
type platformHubVersionControlGitHubConnectionIDValidator struct{}

var _ validator.String = platformHubVersionControlGitHubConnectionIDValidator{}
var platformHubVersionControlGitHubConnectionIDPattern = regexp.MustCompile(`^GitHubAppConnections-[0-9]+$`)

func (platformHubVersionControlGitHubConnectionIDValidator) Description(context.Context) string {
	return "must be a Platform Hub GitHub App connection ID of the form `GitHubAppConnections-<number>`"
}

func (platformHubVersionControlGitHubConnectionIDValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlGitHubConnectionIDValidator{}.Description(ctx)
}

func (platformHubVersionControlGitHubConnectionIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub GitHub App connection ID",
			fmt.Sprintf("Attribute %s must not be blank. Octopus answers `Value cannot be null. (Parameter 'gitHubAppConnectionId')`", req.Path))
		return
	}
	if !platformHubVersionControlGitHubConnectionIDPattern.MatchString(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub GitHub App connection ID",
			fmt.Sprintf("Attribute %s %q must be of the form `GitHubAppConnections-<number>`. Octopus stores padded, lower-case or wrong-prefix IDs verbatim, leaving a reference that can never resolve", req.Path, value))
	}
}

// platformHubVersionControlProtectedPatternsValidator refuses blank or padded patterns.
// Measured on 2027.0.13669: a blank pattern is stored as null and disappears from the
// answer, so it can never converge.
type platformHubVersionControlProtectedPatternsValidator struct{}

var _ validator.Set = platformHubVersionControlProtectedPatternsValidator{}

func (platformHubVersionControlProtectedPatternsValidator) Description(context.Context) string {
	return "elements must not be blank or padded"
}

func (platformHubVersionControlProtectedPatternsValidator) MarkdownDescription(ctx context.Context) string {
	return platformHubVersionControlProtectedPatternsValidator{}.Description(ctx)
}

func (platformHubVersionControlProtectedPatternsValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		if strings.TrimSpace(value.ValueString()) == "" || strings.TrimSpace(value.ValueString()) != value.ValueString() {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid protected branch name pattern",
				fmt.Sprintf("Attribute %s contains %q, which is blank or padded. Octopus stores a blank pattern as null, so it disappears from the answer", req.Path, value.ValueString()))
			return
		}
	}
}
