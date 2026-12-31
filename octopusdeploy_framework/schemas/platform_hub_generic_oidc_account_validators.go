package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators in this file fit the Platform Hub Generic OIDC account. The name and
// the description follow the same rules as every other account, because
// Account.ChangeName and Account.ChangeDescription in Octopus.Core do the trimming
// and the length checks for all of them; the audience is the one this account type
// adds. Every message quotes what the local source build (0.0.0-local) answered when
// the value was sent to the create endpoint.

// platformHubGenericOidcAccountNameValidator refuses the names Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the create
// handler and Account.ChangeName trim the stored name and answer the trimmed value, so
// a padded name ends the apply with an inconsistent result on create and shows a change
// on every later plan after an update; a blank name is refused with "The Name field is
// required."; a name over 200 characters counted in UTF-16 code units is refused with
// "Name is too long. Maximum length is 200 characters." (200 characters store); and
// "all" in any case with "Name must not be called 'all'.". A name that is a date and
// time is stored in another form, for example 01/01/2024 00:00:00, while a date-only
// text such as 2024-01-01 is stored as written. Names are unique across the whole
// instance - Platform Hub accounts are system-scoped - ignoring case, and a second
// account with the same name is refused with "This account name has already been used.
// Please choose a different name."; that refusal is apply-only, because no plan can
// see the other accounts.
type platformHubGenericOidcAccountNameValidator struct{}

var _ validator.String = platformHubGenericOidcAccountNameValidator{}

func (platformHubGenericOidcAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubGenericOidcAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGenericOidcAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Platform Hub Generic OIDC Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Platform Hub Generic OIDC Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > MaximumGenericOidcAccountNameLength:
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Generic OIDC Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than %d with \"Name is too long. Maximum length is 200 characters.\".", utf16Length(value), MaximumGenericOidcAccountNameLength))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Platform Hub Generic OIDC Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Generic OIDC Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubGenericOidcAccountDescriptionValidator refuses the descriptions Octopus
// trims, refuses, or stores in another form. Measured on the local source build: the
// description is trimmed as it is stored (Account.ChangeDescription) and answered
// trimmed, so a padded description ends the apply with an inconsistent result; a
// description over 10240 characters counted in UTF-16 code units is refused with "The
// input must not exceed 10240 characters. Current length is 10241 characters." (10240
// characters store); and a description that is a date and time is stored in another
// form, for example 01/01/2024 00:00:00, while a date-only text is stored as written.
type platformHubGenericOidcAccountDescriptionValidator struct{}

var _ validator.String = platformHubGenericOidcAccountDescriptionValidator{}

func (platformHubGenericOidcAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubGenericOidcAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGenericOidcAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Platform Hub Generic OIDC Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > MaximumGenericOidcAccountDescriptionLength:
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Generic OIDC Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than %d with \"The input must not exceed 10240 characters.\".", utf16Length(value), MaximumGenericOidcAccountDescriptionLength))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Generic OIDC Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// platformHubGenericOidcAccountAudienceValidator refuses the audiences Octopus trims
// or stores in another form. Measured on the local source build: the details mapper
// trims the stored audience (GenericOidcAccountDetailsMapper.CreateModel), so a padded
// audience ends the apply with an inconsistent result; and one that is a date and time
// is stored in another form, for example 01/01/2024 00:00:00, while a date-only text is
// stored as written. Unlike the GCP OpenID Connect account, Octopus has no rule that
// refuses a blank audience for this type - it stores a blank one as the empty audience -
// so a blank value is accepted here.
type platformHubGenericOidcAccountAudienceValidator struct{}

var _ validator.String = platformHubGenericOidcAccountAudienceValidator{}

func (platformHubGenericOidcAccountAudienceValidator) Description(context.Context) string {
	return "must not start or end with white space, and must not be a date and time"
}

func (v platformHubGenericOidcAccountAudienceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGenericOidcAccountAudienceValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		// A blank audience is stored as the empty audience, which the account accepts.
	case trimmed != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Platform Hub Generic OIDC Account Audience",
			"Attribute audience must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Generic OIDC Account Audience Looks Like a Date",
			fmt.Sprintf("Attribute audience is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the audience in another way.", value))
	}
}
