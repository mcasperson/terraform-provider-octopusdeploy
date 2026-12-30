package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// platformHubAwsAccountNameValidator refuses the names Octopus trims, refuses, or
// stores in another form. Measured on the local source build (0.0.0-local): the
// create handler and PlatformHubAccount.ChangeName both trim the stored name and
// answer the trimmed value, so a padded name ends the apply with an inconsistent
// result on create and shows a change on every later plan after an update; a blank
// name is refused with "The Name field is required."; a name over 200 characters
// counted in UTF-16 code units with "Name is too long. Maximum length is 200
// characters."; and "all" in any case, which is refused on create with "Name must
// not be called 'all'." and on modify with "'Name' must not be equal to 'all'.".
// A name that is a date and time is stored in another form, for example
// 01/01/2024 00:00:00. Names are unique across the whole instance - Platform Hub
// accounts are system-scoped - ignoring case, and a second account with the same
// name is refused with "This account name has already been used. Please choose a
// different name."
type platformHubAwsAccountNameValidator struct{}

var _ validator.String = platformHubAwsAccountNameValidator{}

func (platformHubAwsAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubAwsAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank AWS Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "AWS Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200 with \"Name is too long. Maximum length is 200 characters.\"", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved AWS Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "AWS Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubAwsAccountAccessKeyValidator refuses the access keys Octopus trims or
// stores in another form. Measured on the local source build: the details mapper
// trims the stored access key (AmazonWebServicesAccountDetailsMapper.CreateModel),
// so a padded key ends the apply with an inconsistent result on create and shows a
// change on every later plan after an update; a blank key is refused with "Access
// Key is required."; and a key that is a date and time is stored in another form,
// for example 01/01/2024 00:00:00, which breaks every request signed with it. The
// key has no length limit, because the account details are a JSON document.
type platformHubAwsAccountAccessKeyValidator struct{}

var _ validator.String = platformHubAwsAccountAccessKeyValidator{}

func (platformHubAwsAccountAccessKeyValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, and must not be a date and time"
}

func (v platformHubAwsAccountAccessKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsAccountAccessKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank AWS Account Access Key",
			"Attribute access_key must not be blank; Octopus answers \"Access Key is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS Account Access Key",
			"Attribute access_key must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "AWS Account Access Key Looks Like a Date",
			fmt.Sprintf("Attribute access_key is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, and every request signed with the stored key then fails. Write the key in another way.", value))
	}
}

// platformHubAwsAccountSecretKeyValidator refuses a blank secret and warns about a
// padded one. Octopus stores a secret of only white space (measured on the local
// source build: a secret of three spaces is accepted), and every request signed
// with it then fails; the schema used to allow that, because an empty secret is
// refused while a white-space one is not. A secret with white space around it is
// stored exactly as written, so a line break at the end, as file() returns it,
// makes the key useless - the plan warns, as it does for the space AWS account. A
// secret that is a date and time is stored in another form, which no plan can show
// because Octopus never returns the secret. The diagnostics hold no attribute path
// for the secret itself, because Terraform would then print the line of the
// configuration, and that line holds the secret.
type platformHubAwsAccountSecretKeyValidator struct{}

var _ validator.String = platformHubAwsAccountSecretKeyValidator{}

func (platformHubAwsAccountSecretKeyValidator) Description(context.Context) string {
	return "must not be blank, and should not start or end with white space or be a date and time"
}

func (v platformHubAwsAccountSecretKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsAccountSecretKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddError("Blank AWS Account Secret Key",
			"Attribute secret_key must not be blank; Octopus stores a secret of only white space, and every request signed with it then fails.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddWarning("The secret key starts or ends with white space",
			"Attribute secret_key has white space around it. Octopus stores the secret exactly as it is written, including the white space, so requests signed with it are refused. A line break at the end often comes from file(). Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddError("AWS Account Secret Key Looks Like a Date",
			"Attribute secret_key is a date and time. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, and the stored secret is not the one configured. Octopus never returns the secret, so no plan can show the difference.")
	}
}

// platformHubAwsAccountDescriptionValidator refuses the descriptions Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the
// description is trimmed as it is stored (Account.ChangeDescription) and answered
// trimmed, so a padded description ends the apply with an inconsistent result on
// create and shows a change on every later plan after an update; a description over
// 10240 characters counted in UTF-16 code units is refused with "The input must not
// exceed 10240 characters."; and a description that is a date and time is stored in
// another form, for example 01/01/2024 00:00:00.
type platformHubAwsAccountDescriptionValidator struct{}

var _ validator.String = platformHubAwsAccountDescriptionValidator{}

func (platformHubAwsAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubAwsAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAwsAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded AWS Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "AWS Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240.", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "AWS Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}
