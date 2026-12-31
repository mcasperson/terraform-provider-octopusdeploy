package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators in this file fit the Platform Hub GCP OpenID Connect account. The name
// and the description follow the same rules as every other account, because
// Account.ChangeName and Account.ChangeDescription in Octopus.Core do the trimming
// and the length checks for all of them; the audience and the slug are the ones this
// account type adds. Every message quotes what the local source build (0.0.0-local)
// answered when the value was sent to the create endpoint.

// platformHubGcpOpenIDConnectAccountNameValidator refuses the names Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the create
// handler and Account.ChangeName trim the stored name and answer the trimmed value, so
// a padded name ends the apply with an inconsistent result on create and shows a change
// on every later plan after an update; a blank name is refused with "The Name field is
// required."; a name over 200 characters counted in UTF-16 code units with "Name is too
// long. Maximum length is 200 characters." (200 characters store); and "all" in any case
// with "Name must not be called 'all'.". A name that is a date and time is stored in
// another form, for example 01/01/2024 00:00:00, while a date-only text such as
// 2024-01-01 is stored as written. Names are unique across the whole instance -
// Platform Hub accounts are system-scoped - ignoring case, and a second account with the
// same name is refused with "This account name has already been used. Please choose a
// different name."; that refusal is apply-only, because no plan can see the other
// accounts.
type platformHubGcpOpenIDConnectAccountNameValidator struct{}

var _ validator.String = platformHubGcpOpenIDConnectAccountNameValidator{}

func (platformHubGcpOpenIDConnectAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubGcpOpenIDConnectAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpOpenIDConnectAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank GCP OpenID Connect Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded GCP OpenID Connect Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > MaximumGcpOpenIDConnectAccountNameLength:
		resp.Diagnostics.AddAttributeError(req.Path, "GCP OpenID Connect Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than %d with \"Name is too long. Maximum length is 200 characters.\".", utf16Length(value), MaximumGcpOpenIDConnectAccountNameLength))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved GCP OpenID Connect Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "GCP OpenID Connect Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubGcpOpenIDConnectAccountDescriptionValidator refuses the descriptions
// Octopus trims, refuses, or stores in another form. Measured on the local source build:
// the description is trimmed as it is stored (Account.ChangeDescription) and answered
// trimmed, so a padded description ends the apply with an inconsistent result; a
// description over 10240 characters counted in UTF-16 code units is refused with "The
// input must not exceed 10240 characters. Current length is 10241 characters." (10240
// characters store); and a description that is a date and time is stored in another form,
// for example 01/01/2024 00:00:00, while a date-only text is stored as written.
type platformHubGcpOpenIDConnectAccountDescriptionValidator struct{}

var _ validator.String = platformHubGcpOpenIDConnectAccountDescriptionValidator{}

func (platformHubGcpOpenIDConnectAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubGcpOpenIDConnectAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpOpenIDConnectAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded GCP OpenID Connect Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > MaximumGcpOpenIDConnectAccountDescriptionLength:
		resp.Diagnostics.AddAttributeError(req.Path, "GCP OpenID Connect Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than %d with \"The input must not exceed 10240 characters.\".", utf16Length(value), MaximumGcpOpenIDConnectAccountDescriptionLength))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "GCP OpenID Connect Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// platformHubGcpOpenIDConnectAccountAudienceValidator refuses the audiences Octopus
// trims, refuses, or stores in another form. Measured on the local source build: the
// details mapper trims the stored audience (GoogleCloudOidcAccountDetailsMapper.
// CreateModel), so a padded audience ends the apply with an inconsistent result; a
// blank one - white space included, because it trims to nothing before the validator
// sees it - is refused with "Audience is required."; and one that is a date and time is
// stored in another form, for example 01/01/2024 00:00:00, while a date-only text is
// stored as written.
type platformHubGcpOpenIDConnectAccountAudienceValidator struct{}

var _ validator.String = platformHubGcpOpenIDConnectAccountAudienceValidator{}

func (platformHubGcpOpenIDConnectAccountAudienceValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, and must not be a date and time"
}

func (v platformHubGcpOpenIDConnectAccountAudienceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpOpenIDConnectAccountAudienceValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank GCP OpenID Connect Account Audience",
			"Attribute audience must not be blank; Octopus trims it to nothing and answers \"Audience is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded GCP OpenID Connect Account Audience",
			"Attribute audience must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "GCP OpenID Connect Account Audience Looks Like a Date",
			fmt.Sprintf("Attribute audience is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the audience in another way.", value))
	}
}

// platformHubGcpOpenIDConnectAccountSlugPattern is the pattern the slug of an account
// has to match: the one in Ensure.SlugRegex in Octopus.Core. The first segment holds
// lower-case letters and numbers, and every later one between dashes may also hold
// upper-case letters, which a measurement on the local source build confirmed ("abc-DEF"
// stores and is answered as written).
var platformHubGcpOpenIDConnectAccountSlugPattern = regexp.MustCompile(`^[\p{Ll}\p{N}]+(?:-[\p{L}\p{N}]+)*$`)

// platformHubGcpOpenIDConnectAccountSlugValidator refuses the slugs Octopus refuses,
// replaces, or cannot store. Measured on the local source build: a slug that does not
// match the pattern is refused with "Invalid slug '<slug>', slugs can only contain
// lowercase letters, numbers, and dashes."; an empty slug is replaced - the create
// derives one from the name and an update keeps the slug the account already holds - so
// a configuration writing "" ends the apply with an inconsistent result; and a slug over
// 210 characters counted in UTF-16 code units is not refused but answers a 500, because
// the Slug column of the PlatformHub.Account table is nvarchar(210) and SQL Server
// refuses the write with "String or binary data would be truncated". Slugs are unique
// across the whole instance, and a second account with the same one is refused with "An
// account with this slug already exists. Please choose a different slug."; that refusal
// is apply-only, because no plan can see the other accounts.
type platformHubGcpOpenIDConnectAccountSlugValidator struct{}

var _ validator.String = platformHubGcpOpenIDConnectAccountSlugValidator{}

func (platformHubGcpOpenIDConnectAccountSlugValidator) Description(context.Context) string {
	return "must not be blank, must contain only lower-case letters, numbers and dashes, and must be at most 210 characters long"
}

func (v platformHubGcpOpenIDConnectAccountSlugValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpOpenIDConnectAccountSlugValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank GCP OpenID Connect Account Slug",
			"Attribute slug must not be blank; Octopus replaces an empty slug - it derives one from the name when the account is created and keeps the stored one when the account is updated - so the apply would end with an inconsistent result. Leave the attribute out to have Octopus derive one from the name.")
	case !platformHubGcpOpenIDConnectAccountSlugPattern.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid GCP OpenID Connect Account Slug",
			fmt.Sprintf("Attribute slug is %q. Octopus only accepts lower-case letters and numbers, with dashes between them, and refuses everything else with \"Invalid slug '%s', slugs can only contain lowercase letters, numbers, and dashes.\". Leave the attribute out to have Octopus derive one from the name.", value, value))
	case utf16Length(value) > maximumPlatformHubGcpOpenIDConnectAccountSlugLength:
		resp.Diagnostics.AddAttributeError(req.Path, "GCP OpenID Connect Account Slug Too Long",
			fmt.Sprintf("Attribute slug is %d characters long; Octopus counts characters in UTF-16 code units, stores a slug in a column of %d characters, and answers a 500 - \"String or binary data would be truncated in table 'Octopus.PlatformHub.Account', column 'Slug'\" - for anything longer.", utf16Length(value), maximumPlatformHubGcpOpenIDConnectAccountSlugLength))
	}
}

// maximumPlatformHubGcpOpenIDConnectAccountSlugLength is the length of the Slug column
// of the PlatformHub.Account table, which the initial database schema defines as
// nvarchar(210). A longer slug is not refused with a validation message but fails when
// the row is written.
const maximumPlatformHubGcpOpenIDConnectAccountSlugLength = 210
