package schemas

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// platformHubGcpAccountNameValidator refuses the names Octopus trims, refuses, or
// stores in another form. Measured on the local source build (0.0.0-local): the
// create handler and PlatformHubAccount.ChangeName both trim the stored name and
// answer the trimmed value, so a padded name ends the apply with an inconsistent
// result on create and shows a change on every later plan after an update; a
// blank name is refused with "The Name field is required."; a name over 200
// characters counted in UTF-16 code units with "Name is too long. Maximum length
// is 200 characters." (100 emoji, 200 code units, store); and "all" in any case
// with "Name must not be called 'all'.". A name that is a date and time is stored
// in another form, for example 01/01/2024 00:00:00 - measured for this account
// type as well. Names are unique across the whole instance - Platform Hub
// accounts are system-scoped - ignoring case, and a second account with the same
// name is refused with "This account name has already been used. Please choose a
// different name."; that refusal is apply-only, because no plan can see the other
// accounts.
type platformHubGcpAccountNameValidator struct{}

var _ validator.String = platformHubGcpAccountNameValidator{}

func (platformHubGcpAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubGcpAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank GCP Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded GCP Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "GCP Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200 with \"Name is too long. Maximum length is 200 characters.\"", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved GCP Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "GCP Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubGcpAccountDescriptionValidator refuses the descriptions Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the
// description is trimmed as it is stored (Account.ChangeDescription) and answered
// trimmed, so a padded description ends the apply with an inconsistent result on
// create and shows a change on every later plan after an update; a description over
// 10240 characters counted in UTF-16 code units is refused with "The input must not
// exceed 10240 characters. Current length is N characters."; and a description that
// is a date and time is stored in another form, for example 01/01/2024 00:00:00.
type platformHubGcpAccountDescriptionValidator struct{}

var _ validator.String = platformHubGcpAccountDescriptionValidator{}

func (platformHubGcpAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubGcpAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded GCP Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "GCP Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240.", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "GCP Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// platformHubGcpAccountJsonKeyValidator refuses a blank key, refuses a key Octopus
// stores in another form, and warns about a key that is not the base64 encoding of
// a service account key file. Measured on the local source build: Octopus stores
// an empty or a white-space-only key and answers nothing about it, and the account
// test then fails; Octopus makes no format check when the account is saved, but
// GoogleCloudAccountVerifier base64-decodes the stored key (Convert.FromBase64String)
// before it reads it as JSON, so a raw JSON key - what the example used to write -
// stores and then fails every account test with an internal error. A key that is a
// date and time is stored in another form, for example 01/01/2024 00:00:00, which
// no plan can show because Octopus never returns the key.
//
// The key is sensitive, so no diagnostic for it carries an attribute path - Terraform
// would print the line of the configuration, and that line holds the key - and none
// of them prints the key. White space around a key is not a defect: Octopus's own
// decoder ignores it, as the account test's does, so a key written with file() and
// its trailing line break still works.
type platformHubGcpAccountJsonKeyValidator struct{}

var _ validator.String = platformHubGcpAccountJsonKeyValidator{}

func (platformHubGcpAccountJsonKeyValidator) Description(context.Context) string {
	return "must not be blank, must not be a date and time, and should be the base64 encoding of a service account key file"
}

func (v platformHubGcpAccountJsonKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubGcpAccountJsonKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddError("Blank GCP Account json_key",
			"Attribute json_key must not be blank; Octopus stores a blank key and the account test then fails with `Error reading JSON key file, please ensure file is correct. The key file must be a Google Cloud service account key.` Write the base64 encoding of the key file, for example filebase64(\"service-account-key.json\").")
		return
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddError("GCP Account json_key Looks Like a Date",
			"Attribute json_key is a date and time. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, and the stored key is not the one configured. Octopus never returns the key, so no plan can show the difference.")
		return
	}

	if !platformHubGcpAccountKeyDecodesToJSON(value) {
		resp.Diagnostics.AddWarning("The json_key is not the base64 encoding of a service account key file",
			"Octopus base64-decodes the json_key when it tests the account and reads the result as a Google Cloud service account key file, so a key that is not base64 text - such as the JSON of the key file itself - stores and then fails every account test. Write the base64 encoding of the key file, for example filebase64(\"service-account-key.json\") or base64encode(file(\"service-account-key.json\")).")
	}
}

// platformHubGcpAccountKeyDecodesToJSON reports whether the value decodes, the way
// the account test of Octopus decodes it - ignoring white space and accepting both
// the standard and the URL-safe base64 alphabets - to a text that looks like the
// JSON of a service account key file.
func platformHubGcpAccountKeyDecodesToJSON(value string) bool {
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n', '\v', '\f':
			return -1
		}
		return r
	}, value)
	if compact == "" {
		return false
	}

	var decoded []byte
	var err error
	if strings.ContainsAny(compact, "-_") {
		decoded, err = base64.URLEncoding.DecodeString(compact)
	} else {
		decoded, err = base64.StdEncoding.DecodeString(compact)
	}
	if err != nil {
		// The decoders are the strict ones, matching the account test's
		// Convert.FromBase64String (verified on .NET 10): base64 without its
		// padding is refused, white space around it is ignored.
		return false
	}

	return strings.HasPrefix(strings.TrimSpace(string(decoded)), "{")
}
