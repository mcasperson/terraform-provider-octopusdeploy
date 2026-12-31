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

func TestPlatformHubGenericOidcAccountNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my account":                    "none",
		"my-account_1.2":                "none",
		"ünïcode account":               "none",
		strings.Repeat("a", 200):        "none",
		strings.Repeat("🀄", 100):        "none", // 200 UTF-16 code units
		"":                              "Blank Platform Hub Generic OIDC Account Name",
		"   ":                           "Blank Platform Hub Generic OIDC Account Name",
		"\n":                            "Blank Platform Hub Generic OIDC Account Name",
		" my account":                   "Padded Platform Hub Generic OIDC Account Name",
		"my account ":                   "Padded Platform Hub Generic OIDC Account Name",
		"\nmy account":                  "Padded Platform Hub Generic OIDC Account Name",
		"my account\t":                  "Padded Platform Hub Generic OIDC Account Name",
		strings.Repeat("a", 201):        "Platform Hub Generic OIDC Account Name Too Long",
		strings.Repeat("🀄", 101):        "Platform Hub Generic OIDC Account Name Too Long", // 202 UTF-16 code units
		"all":                           "Reserved Platform Hub Generic OIDC Account Name",
		"ALL":                           "Reserved Platform Hub Generic OIDC Account Name",
		"All":                           "Reserved Platform Hub Generic OIDC Account Name",
		"2024-01-01T00:00:00":           "Platform Hub Generic OIDC Account Name Looks Like a Date",
		"2024-01-01T00:00:00Z":          "Platform Hub Generic OIDC Account Name Looks Like a Date",
		"2024-01-01T00:00:00.123+01:00": "Platform Hub Generic OIDC Account Name Looks Like a Date",
		"/Date(1704067200000)/":         "Platform Hub Generic OIDC Account Name Looks Like a Date",
		"2024-01-01":                    "none", // not a date and time to Octopus's reader
		"account-2024-01-01":            "none", // only a whole date-like text is rewritten
		"2024-01-01T00:00:00extra":      "none", // not a whole date-like text
	} {
		resp := &validator.StringResponse{}
		platformHubGenericOidcAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	platformHubGenericOidcAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGenericOidcAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestPlatformHubGenericOidcAccountDescriptionValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a description":            "none",
		"":                         "none", // the schema defaults it; an empty one is stored
		strings.Repeat("a", 10240): "none",
		" description":             "Padded Platform Hub Generic OIDC Account Description",
		"description ":             "Padded Platform Hub Generic OIDC Account Description",
		"\tdescription":            "Padded Platform Hub Generic OIDC Account Description",
		"   ":                      "Padded Platform Hub Generic OIDC Account Description",
		strings.Repeat("a", 10241): "Platform Hub Generic OIDC Account Description Too Long",
		strings.Repeat("🀄", 5121):  "Platform Hub Generic OIDC Account Description Too Long", // 10242 UTF-16 code units
		"2024-01-01T00:00:00":      "Platform Hub Generic OIDC Account Description Looks Like a Date",
		"2024-01-01":               "none",
	} {
		resp := &validator.StringResponse{}
		platformHubGenericOidcAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubGenericOidcAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGenericOidcAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

// Unlike the GCP OpenID Connect account, Octopus has no rule that refuses a blank
// audience for this account type - it stores a blank one as the empty audience - so a
// blank value is accepted here.
func TestPlatformHubGenericOidcAccountAudienceValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a":                          "none",
		"api://default":              "none",
		"api://accounts.example.com": "none",
		"":                           "none", // Octopus stores a blank audience for this type
		"   ":                        "none", // it trims it to the empty audience
		" a":                         "Padded Platform Hub Generic OIDC Account Audience",
		"a ":                         "Padded Platform Hub Generic OIDC Account Audience",
		"\taudience":                 "Padded Platform Hub Generic OIDC Account Audience",
		"2024-01-01T00:00:00":        "Platform Hub Generic OIDC Account Audience Looks Like a Date",
		"2024-01-01T00:00:00Z":       "Platform Hub Generic OIDC Account Audience Looks Like a Date",
		"2024-01-01":                 "none", // not a date and time to Octopus's reader
	} {
		resp := &validator.StringResponse{}
		platformHubGenericOidcAccountAudienceValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubGenericOidcAccountAudienceValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGenericOidcAccountAudienceValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}
