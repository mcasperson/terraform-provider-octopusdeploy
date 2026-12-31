package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The name and description follow the same rules as every other Platform Hub account, because
// Account.ChangeName and Account.ChangeDescription do the trimming and the length checks for all
// of them. Measured on the local Docker build (2027.0.13669): Octopus trims the name, the
// description and the username as it stores them and answers the trimmed value, refuses a blank
// name, a name over 200 characters counted in UTF-16 code units, "all" in any case, and a
// description over 10240 characters, and stores a date and time in another form, for example
// 01/01/2024 00:00:00. It also accepts a blank or whitespace-only password, which makes the
// credential useless, and stores a padded password exactly as written. Every one of those
// reached apply as an opaque error, an inconsistent result, or a permanent plan diff; the plan
// refuses them now.

type platformHubUsernamePasswordAccountNameValidator struct{}

var _ validator.String = platformHubUsernamePasswordAccountNameValidator{}

func (platformHubUsernamePasswordAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubUsernamePasswordAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubUsernamePasswordAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Platform Hub Username-Password Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Platform Hub Username-Password Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Username-Password Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200 with \"Name is too long. Maximum length is 200 characters.\".", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Platform Hub Username-Password Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Username-Password Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

type platformHubUsernamePasswordAccountDescriptionValidator struct{}

var _ validator.String = platformHubUsernamePasswordAccountDescriptionValidator{}

func (platformHubUsernamePasswordAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubUsernamePasswordAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubUsernamePasswordAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Platform Hub Username-Password Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Username-Password Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240 with \"The input must not exceed 10240 characters.\".", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Username-Password Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

type platformHubUsernamePasswordAccountUsernameValidator struct{}

var _ validator.String = platformHubUsernamePasswordAccountUsernameValidator{}

func (platformHubUsernamePasswordAccountUsernameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, and must not be a date and time"
}

func (v platformHubUsernamePasswordAccountUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubUsernamePasswordAccountUsernameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Platform Hub Username-Password Account Username",
			"Attribute username must not be blank; Octopus refuses it with \"'Username' must not be empty.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Platform Hub Username-Password Account Username",
			"Attribute username must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Username-Password Account Username Looks Like a Date",
			fmt.Sprintf("Attribute username is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the username in another way.", value))
	}
}

// The password diagnostics hold no attribute path, because Terraform would then print the line
// of the configuration, and that line holds the password.
type platformHubUsernamePasswordAccountPasswordValidator struct{}

var _ validator.String = platformHubUsernamePasswordAccountPasswordValidator{}

func (platformHubUsernamePasswordAccountPasswordValidator) Description(context.Context) string {
	return "must not be blank, and should not start or end with white space or be a date and time"
}

func (v platformHubUsernamePasswordAccountPasswordValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubUsernamePasswordAccountPasswordValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddError("Blank Platform Hub Username-Password Account Password",
			"Attribute password must not be blank; Octopus stores a password of only white space, and sign-ins with it then fail.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddWarning("The password starts or ends with white space",
			"Attribute password has white space around it. Octopus stores the password exactly as it is written, including the white space, so sign-ins with it are refused. A line break at the end often comes from file(). Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddError("Platform Hub Username-Password Account Password Looks Like a Date",
			"Attribute password is a date and time. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, and the stored password is not the one configured. Octopus never returns the password, so no plan can show the difference.")
	}
}
