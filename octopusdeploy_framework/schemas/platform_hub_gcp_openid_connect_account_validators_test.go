package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPlatformHubGcpOpenIDConnectAccountNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my account":                    "none",
		"my-account_1.2":                "none",
		"ünïcode account":               "none",
		strings.Repeat("a", 200):        "none",
		strings.Repeat("🀄", 100):        "none", // 200 UTF-16 code units
		"":                              "Blank GCP OpenID Connect Account Name",
		"   ":                           "Blank GCP OpenID Connect Account Name",
		"\n":                            "Blank GCP OpenID Connect Account Name",
		" my account":                   "Padded GCP OpenID Connect Account Name",
		"my account ":                   "Padded GCP OpenID Connect Account Name",
		"\nmy account":                  "Padded GCP OpenID Connect Account Name",
		"my account\t":                  "Padded GCP OpenID Connect Account Name",
		strings.Repeat("a", 201):        "GCP OpenID Connect Account Name Too Long",
		strings.Repeat("🀄", 101):        "GCP OpenID Connect Account Name Too Long", // 202 UTF-16 code units
		"all":                           "Reserved GCP OpenID Connect Account Name",
		"ALL":                           "Reserved GCP OpenID Connect Account Name",
		"All":                           "Reserved GCP OpenID Connect Account Name",
		"2024-01-01T00:00:00":           "GCP OpenID Connect Account Name Looks Like a Date",
		"2024-01-01T00:00:00Z":          "GCP OpenID Connect Account Name Looks Like a Date",
		"2024-01-01T00:00:00.123+01:00": "GCP OpenID Connect Account Name Looks Like a Date",
		"/Date(1704067200000)/":         "GCP OpenID Connect Account Name Looks Like a Date",
		"2024-01-01":                    "none", // not a date and time to Octopus's reader
		"account-2024-01-01":            "none", // only a whole date-like text is rewritten
		"2024-01-01T00:00:00extra":      "none", // not a whole date-like text
	} {
		resp := &validator.StringResponse{}
		platformHubGcpOpenIDConnectAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestPlatformHubGcpOpenIDConnectAccountDescriptionValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a description":            "none",
		"":                         "none", // the schema defaults it; an empty one is stored
		strings.Repeat("a", 10240): "none",
		" description":             "Padded GCP OpenID Connect Account Description",
		"description ":             "Padded GCP OpenID Connect Account Description",
		"\tdescription":            "Padded GCP OpenID Connect Account Description",
		"   ":                      "Padded GCP OpenID Connect Account Description",
		strings.Repeat("a", 10241): "GCP OpenID Connect Account Description Too Long",
		strings.Repeat("🀄", 5121):  "GCP OpenID Connect Account Description Too Long", // 10242 UTF-16 code units
		"2024-01-01T00:00:00":      "GCP OpenID Connect Account Description Looks Like a Date",
		"2024-01-01":               "none",
	} {
		resp := &validator.StringResponse{}
		platformHubGcpOpenIDConnectAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestPlatformHubGcpOpenIDConnectAccountAudienceValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a":                          "none",
		"api://accounts.example.com": "none",
		"//iam.googleapis.com/projects/000000000000/locations/global/workloadIdentityPools/octopus/providers/octopus": "none",
		"":                     "Blank GCP OpenID Connect Account Audience",
		"   ":                  "Blank GCP OpenID Connect Account Audience",
		"\n":                   "Blank GCP OpenID Connect Account Audience",
		" a":                   "Padded GCP OpenID Connect Account Audience",
		"a ":                   "Padded GCP OpenID Connect Account Audience",
		"\taudience":           "Padded GCP OpenID Connect Account Audience",
		"2024-01-01T00:00:00":  "GCP OpenID Connect Account Audience Looks Like a Date",
		"2024-01-01T00:00:00Z": "GCP OpenID Connect Account Audience Looks Like a Date",
		"2024-01-01":           "none", // not a date and time to Octopus's reader
	} {
		resp := &validator.StringResponse{}
		platformHubGcpOpenIDConnectAccountAudienceValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountAudienceValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountAudienceValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

// The slug pattern is the one in Ensure.SlugRegex in Octopus.Core: the first segment holds
// lower-case letters and numbers, and every later one between dashes may also hold upper-case
// letters. A slug over 210 characters is not refused with a validation message but fails with
// a 500, because the Slug column of the PlatformHub.Account table is nvarchar(210).
func TestPlatformHubGcpOpenIDConnectAccountSlugValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my-account":             "none",
		"account123":             "none",
		"abc-DEF":                "none", // later segments may hold upper-case letters
		"a1-b2-c3":               "none",
		"ünïcode":                "none", // \p{Ll} covers it
		strings.Repeat("a", 210): "none",
		"":                       "Blank GCP OpenID Connect Account Slug",
		"   ":                    "Blank GCP OpenID Connect Account Slug",
		"\n":                     "Blank GCP OpenID Connect Account Slug",
		"My Account":             "Invalid GCP OpenID Connect Account Slug",
		"my_account":             "Invalid GCP OpenID Connect Account Slug",
		"my account":             "Invalid GCP OpenID Connect Account Slug",
		"my-account!":            "Invalid GCP OpenID Connect Account Slug",
		"-leading":               "Invalid GCP OpenID Connect Account Slug",
		"trailing-":              "Invalid GCP OpenID Connect Account Slug",
		"a--b":                   "Invalid GCP OpenID Connect Account Slug",
		"ABC":                    "Invalid GCP OpenID Connect Account Slug", // the first segment has no upper-case letters
		strings.Repeat("a", 211): "GCP OpenID Connect Account Slug Too Long",
	} {
		resp := &validator.StringResponse{}
		platformHubGcpOpenIDConnectAccountSlugValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("slug"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountSlugValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("slug"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGcpOpenIDConnectAccountSlugValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("slug"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}
