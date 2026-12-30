package schemas

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The validators in this file fit the Platform Hub AWS OpenID Connect account. The name
// and the description follow the same rules as every other account, because Account.ChangeName
// and Account.ChangeDescription in Octopus.Core do the trimming and the length checks for all
// of them; the role ARN and the session duration are the ones this account type adds. Every
// message quotes what the local source build (0.0.0-local) answered when the value was sent
// to the create endpoint.

// platformHubAwsOIDCAccountNameValidator refuses the names Octopus trims, refuses, or stores
// in another form. Measured on the local source build: the create handler and
// Account.ChangeName trim the stored name and answer the trimmed value, so a padded name ends
// the apply with an inconsistent result on create and shows a change on every later plan after
// an update; a blank name is refused with "The Name field is required."; a name over 200
// characters counted in UTF-16 code units is refused; and "all" in any case is refused with
// "Name must not be called 'all'.". A name that is a date and time is stored in another form,
// for example 01/01/2024 00:00:00. Names are unique across the whole instance - Platform Hub
// accounts are system-scoped - ignoring case, and a second account with the same name is
// refused with "This account name has already been used. Please choose a different name.".
type platformHubAwsOIDCAccountNameValidator struct{}

var _ validator.String = platformHubAwsOIDCAccountNameValidator{}

func (platformHubAwsOIDCAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubAwsOIDCAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsOIDCAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank AWS OIDC Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS OIDC Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "AWS OIDC Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200.", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved AWS OIDC Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "AWS OIDC Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubAwsOIDCAccountDescriptionValidator refuses the descriptions Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the description is
// trimmed as it is stored (Account.ChangeDescription) and answered trimmed, so a padded
// description ends the apply with an inconsistent result; a description over 10240 characters
// counted in UTF-16 code units is refused with "The input must not exceed 10240 characters.";
// and a description that is a date and time is stored in another form, for example
// 01/01/2024 00:00:00.
type platformHubAwsOIDCAccountDescriptionValidator struct{}

var _ validator.String = platformHubAwsOIDCAccountDescriptionValidator{}

func (platformHubAwsOIDCAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubAwsOIDCAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsOIDCAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS OIDC Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "AWS OIDC Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240 with \"The input must not exceed 10240 characters.\".", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "AWS OIDC Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// The role ARN must be the ARN of an IAM role. The SDK AWS OpenID Connect account warns about
// the same shape; the regex is the one in octopusdeploy/account_guards.go.
var awsOIDCRoleArn = regexp.MustCompile(`^arn:[a-z-]+:iam::\d{12}:role/\S+$`)

// platformHubAwsOIDCAccountRoleArnValidator refuses the role ARNs Octopus trims or stores in
// another form, and warns about one that is not the ARN of a role. Measured on the local
// source build: the details mapper trims the stored role ARN (AmazonWebServicesOidcAccount
// DetailsMapper.CreateModel), so a padded ARN ends the apply with an inconsistent result; a
// blank one is refused with "'Role Arn' must not be empty."; and one that is a date and time
// is stored in another form, for example 01/01/2024 00:00:00. Octopus does not check the form
// of a non-blank ARN - its validator accepts any printable text - so a value that is not the
// ARN of a role is stored and AWS refuses it when the account is used; the plan warns.
type platformHubAwsOIDCAccountRoleArnValidator struct{}

var _ validator.String = platformHubAwsOIDCAccountRoleArnValidator{}

func (platformHubAwsOIDCAccountRoleArnValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must not be a date and time, and should be the ARN of an IAM role"
}

func (v platformHubAwsOIDCAccountRoleArnValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsOIDCAccountRoleArnValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank AWS OIDC Account Role ARN",
			"Attribute role_arn must not be blank; Octopus answers \"'Role Arn' must not be empty.\".")
		return
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS OIDC Account Role ARN",
			"Attribute role_arn must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "AWS OIDC Account Role ARN Looks Like a Date",
			fmt.Sprintf("Attribute role_arn is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the role ARN in another way.", value))
		return
	}

	// A value with an Octopus expression is only known when a step runs, so it cannot be
	// checked here; the same skip applies to the SDK account.
	if !strings.Contains(trimmed, "#{") && !awsOIDCRoleArn.MatchString(trimmed) {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The role ARN is not the ARN of an IAM role",
			fmt.Sprintf("Attribute role_arn is %q. Octopus stores it without checking the form, but AWS refuses it when the account assumes the role. The form is arn:aws:iam::<account>:role/<name>.", trimmed))
	}
}

// The limits that AWS documents for the DurationSeconds of AssumeRoleWithWebIdentity. They
// match the SDK guards in octopusdeploy/deployment_target_guards.go.
const (
	minimumAwsOIDCSessionDuration = 900
	maximumAwsOIDCSessionDuration = 43200
)

// platformHubAwsOIDCAccountSessionDurationValidator refuses the session durations that cannot
// be applied and warns about one that AWS refuses. Octopus stores the session duration as text
// without checking it (AmazonWebServicesOidcAccountDetailsMapper.CreateModel takes it from the
// request) and only parses it when it assumes the role
// (AmazonWebServicesOidcAccountExtensionMethods does int.Parse), so a value that is not a whole
// number is stored and then fails every deployment with this account. Measured on the local
// source build: an empty value is stored as nothing and a deployment then fails to parse it, a
// value with white space around it is stored untrimmed but answered trimmed, so the apply ends
// with an inconsistent result, and a value outside the range AWS accepts is stored and then
// refused by AWS. Omit the attribute to use the default of 3600 seconds.
type platformHubAwsOIDCAccountSessionDurationValidator struct{}

var _ validator.String = platformHubAwsOIDCAccountSessionDurationValidator{}

func (platformHubAwsOIDCAccountSessionDurationValidator) Description(context.Context) string {
	return "must be a whole number of seconds between 900 and 43200, must not start or end with white space, and should not be a date and time"
}

func (v platformHubAwsOIDCAccountSessionDurationValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsOIDCAccountSessionDurationValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank AWS OIDC Account Session Duration",
			"Attribute session_duration must not be blank; Octopus stores nothing for it and a deployment then fails to parse the stored value. Omit the attribute to use the default of 3600 seconds.")
		return
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS OIDC Account Session Duration",
			"Attribute session_duration must not have leading or trailing white space; Octopus stores it untrimmed but answers it trimmed, so the apply would end with an inconsistent result. Use trimspace() to remove it.")
		return
	}

	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid AWS OIDC Account Session Duration",
			fmt.Sprintf("Attribute session_duration is %q, which is not a whole number of seconds. Octopus stores any text, but a deployment fails to parse the stored value, so the account cannot assume the role. Write a whole number, or omit the attribute to use the default of 3600 seconds.", value))
		return
	}

	if seconds > math.MaxInt32 {
		resp.Diagnostics.AddAttributeError(req.Path, "AWS OIDC Account Session Duration Too Large",
			fmt.Sprintf("Octopus cannot use a session duration above %d seconds.", math.MaxInt32))
		return
	}

	if seconds < minimumAwsOIDCSessionDuration || seconds > maximumAwsOIDCSessionDuration {
		resp.Diagnostics.AddAttributeWarning(req.Path, "AWS does not accept this session duration",
			fmt.Sprintf("Octopus stores %d seconds, but AWS only accepts %d to %d seconds, so a deployment cannot assume the role.", seconds, minimumAwsOIDCSessionDuration, maximumAwsOIDCSessionDuration))
	}
}

// The subject keys Octopus uses in the subject of the token it mints for an OpenID Connect
// account (OidcSubjectGenerator). The comparison is case-sensitive, and a key that is not
// allowed is left out of the subject; when no key of a list is allowed, Octopus uses the
// defaults. The generator is shared by every OpenID Connect account type, so the Platform Hub
// Azure OpenID Connect account reuses these lists as well.
var (
	platformHubOIDCExecutionSubjectKeys = []string{"space", "project", "project-group", "environment", "tenant", "account", "runbook", "type"}
	platformHubOIDCHealthSubjectKeys    = []string{"space", "account", "target", "type"}
	platformHubOIDCAccountTestKeys      = []string{"space", "account", "type"}
)

// platformHubSubjectKeyValidator warns about a subject key Octopus leaves out of the subject of
// the token. The key is stored as written, but OidcSubjectGenerator only uses the keys it
// recognises, in lower case, so a key that is misspelt or in upper case never reaches the
// subject and the token allows more - or, when no key is recognised, the defaults allow more -
// than the configuration suggests. The SDK AWS OpenID Connect account warns about the same
// thing; this is the Framework version of it.
type platformHubSubjectKeyValidator struct {
	attribute string
	allowed   []string
	defaults  string
}

var _ validator.Set = platformHubSubjectKeyValidator{}

func newPlatformHubSubjectKeyValidator(attribute string, allowed []string, defaults string) platformHubSubjectKeyValidator {
	return platformHubSubjectKeyValidator{attribute: attribute, allowed: allowed, defaults: defaults}
}

func (v platformHubSubjectKeyValidator) Description(context.Context) string {
	return "elements must be one of the keys Octopus recognises"
}

func (v platformHubSubjectKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubSubjectKeyValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		key := value.ValueString()
		if key == "" || slices.Contains(v.allowed, key) {
			continue
		}
		resp.Diagnostics.AddAttributeWarning(req.Path, fmt.Sprintf("Octopus ignores the subject key %q", key),
			fmt.Sprintf("Attribute %s holds the subject key %q, which Octopus does not recognise. It stores the key, but leaves it out of the subject of the token, which then allows more than the configuration suggests. Octopus only uses %s, in lower case. When no key of the list is recognised, it uses %s.", v.attribute, key, strings.Join(v.allowed, ", "), v.defaults))
	}
}
