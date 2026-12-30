package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators in this file fit the Platform Hub certificate. Every message
// quotes what the create and modify endpoints of the local source build
// (0.0.0-local) answered when the value was sent to them.

// platformHubCertificateNameValidator refuses the names Octopus refuses.
// Measured on the local source build: a blank name is refused with "The Name
// field is required.", and a whitespace-only name reaches that refusal too; a
// name over 200 characters ends in a bare 500 from SQL Server, because the
// Name column of PlatformHub.Certificate is nvarchar(200) - "String or binary
// data would be truncated in table 'Octopus.PlatformHub.Certificate', column
// 'Name'."; and "all" in any case is refused with `Name value cannot be "all"`.
// The name is stored as written - Octopus does not trim it - and names need not
// be unique.
type platformHubCertificateNameValidator struct{}

var _ validator.String = platformHubCertificateNameValidator{}

func (platformHubCertificateNameValidator) Description(context.Context) string {
	return "must not be blank, must be at most 200 characters long, and must not be \"all\""
}

func (v platformHubCertificateNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubCertificateNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Platform Hub Certificate Name",
			"Attribute name must not be blank; Octopus refuses a blank name with \"The Name field is required.\".")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Certificate Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus stores names in a column of 200 characters and answers a bare 500 - \"String or binary data would be truncated in table 'Octopus.PlatformHub.Certificate', column 'Name'.\" - for anything longer.", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Platform Hub Certificate Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with `Name value cannot be \"all\"`.")
	}
}

// The slug pattern the server's [Slug] validation attribute and
// PlatformHubCertificate.ChangeSlug enforce, measured on the local source
// build: a slug that does not match is refused with "The slug contains invalid
// characters. It may only contain lowercase letters, '-'s, and numbers.", and
// one over 210 characters with "Slug is too long. Maximum length is 210
// characters.". Slugs are unique across the instance
// ("A platform hub certificate with this slug already exists. Please choose a
// different slug."), which no plan can check.
var platformHubCertificateSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// platformHubCertificateSlugValidator refuses the slugs Octopus refuses. An
// empty slug is refused here rather than sent: the create endpoint omits it
// from the request when the configuration leaves it out, but the modify
// endpoint's ChangeSlug keeps the stored slug when it is given an empty one,
// so an apply writing an empty slug would end with an inconsistent result.
// Leaving the attribute out is how a configuration asks Octopus to derive the
// slug from the name.
type platformHubCertificateSlugValidator struct{}

var _ validator.String = platformHubCertificateSlugValidator{}

func (platformHubCertificateSlugValidator) Description(context.Context) string {
	return "must be omitted to let Octopus derive it, and then must contain only lower-case letters, numbers and dashes between them, at most 210 characters long"
}

func (v platformHubCertificateSlugValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubCertificateSlugValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case value == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Empty Platform Hub Certificate Slug",
			"Attribute slug must not be empty; leave it out to let Octopus derive one from the name. Octopus keeps the stored slug when a modify is given an empty one, so an empty slug ends the apply with an inconsistent result.")
	case !platformHubCertificateSlugPattern.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Platform Hub Certificate Slug",
			fmt.Sprintf("Attribute slug is %q. Octopus only accepts lower-case letters, numbers and dashes between them, and answers \"The slug contains invalid characters. It may only contain lowercase letters, '-'s, and numbers.\".", value))
	case utf16Length(value) > 210:
		resp.Diagnostics.AddAttributeError(req.Path, "Platform Hub Certificate Slug Too Long",
			fmt.Sprintf("Attribute slug is %d characters long; Octopus answers \"Slug is too long. Maximum length is 210 characters.\".", utf16Length(value)))
	}
}
