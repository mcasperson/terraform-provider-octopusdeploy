package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func firstDiagnosticSummary(resp *validator.StringResponse) string {
	if len(resp.Diagnostics) == 0 {
		return "none"
	}
	return resp.Diagnostics[0].Summary()
}

func TestPlatformHubAwsAccountNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my account":                    "none",
		"my-account_1.2":                "none",
		"ünïcode account":               "none",
		strings.Repeat("a", 200):        "none",
		strings.Repeat("🀄", 100):        "none", // 200 UTF-16 code units
		"":                              "Blank AWS Account Name",
		"   ":                           "Blank AWS Account Name",
		"\n":                            "Blank AWS Account Name",
		" my account":                   "Padded AWS Account Name",
		"my account ":                   "Padded AWS Account Name",
		"\nmy account":                  "Padded AWS Account Name",
		"my account\t":                  "Padded AWS Account Name",
		strings.Repeat("a", 201):        "AWS Account Name Too Long",
		strings.Repeat("🀄", 101):        "AWS Account Name Too Long", // 202 UTF-16 code units
		"all":                           "Reserved AWS Account Name",
		"ALL":                           "Reserved AWS Account Name",
		"All":                           "Reserved AWS Account Name",
		"2024-01-01T00:00:00":           "AWS Account Name Looks Like a Date",
		"2024-01-01T00:00:00Z":          "AWS Account Name Looks Like a Date",
		"2024-01-01T00:00:00.123+01:00": "AWS Account Name Looks Like a Date",
		"/Date(1704067200000)/":         "AWS Account Name Looks Like a Date",
		"2024-01-01":                    "none", // not a date and time to Octopus's reader
		"account-2024-01-01":            "none", // only a whole date-like text is rewritten
		"2024-01-01T00:00:00extra":      "none", // not a whole date-like text
	} {
		resp := &validator.StringResponse{}
		platformHubAwsAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	platformHubAwsAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubAwsAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestPlatformHubAwsAccountAccessKeyValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"AKIAIOSFODNN7EXAMPLE":    "none",
		"AKIA IA":                 "none", // white space inside is stored as written
		strings.Repeat("A", 5000): "none", // the details are a JSON document, with no length limit
		"":                        "Blank AWS Account Access Key",
		"   ":                     "Blank AWS Account Access Key",
		"\n":                      "Blank AWS Account Access Key",
		" AKIAIOSFODNN7EXAMPLE":   "Padded AWS Account Access Key",
		"AKIAIOSFODNN7EXAMPLE ":   "Padded AWS Account Access Key",
		"\tAKIAIOSFODNN7EXAMPLE":  "Padded AWS Account Access Key",
		"2024-01-01T00:00:00":     "AWS Account Access Key Looks Like a Date",
		"2024-01-01":              "none",
	} {
		resp := &validator.StringResponse{}
		platformHubAwsAccountAccessKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("access_key"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubAwsAccountAccessKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("access_key"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubAwsAccountAccessKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("access_key"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestPlatformHubAwsAccountSecretKeyValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY": "none",
		"":                    "Blank AWS Account Secret Key",
		"   ":                 "Blank AWS Account Secret Key",
		"\n":                  "Blank AWS Account Secret Key",
		" secret ":            "The secret key starts or ends with white space",
		"secret\n":            "The secret key starts or ends with white space",
		"2024-01-01T00:00:00": "AWS Account Secret Key Looks Like a Date",
		"2024-01-01":          "none",
	} {
		resp := &validator.StringResponse{}
		platformHubAwsAccountSecretKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	// A blank secret is refused and a padded one only warns, because Octopus
	// stores the secret exactly as it is written.
	resp := &validator.StringResponse{}
	platformHubAwsAccountSecretKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue("   ")}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, diag.SeverityError, resp.Diagnostics[0].Severity())

	resp = &validator.StringResponse{}
	platformHubAwsAccountSecretKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue(" secret ")}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, diag.SeverityWarning, resp.Diagnostics[0].Severity())

	// The blank and date diagnostics hold no attribute path, because Terraform
	// would print the line of the configuration, and that line holds the secret:
	// they are added with AddError, never with AddAttributeError.
	resp = &validator.StringResponse{}
	platformHubAwsAccountSecretKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue("  ")}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, "Blank AWS Account Secret Key", resp.Diagnostics[0].Summary())
	_, hasPath := resp.Diagnostics[0].(diag.DiagnosticWithPath)
	require.False(t, hasPath, "the blank secret diagnostic must not carry an attribute path")

	resp = &validator.StringResponse{}
	platformHubAwsAccountSecretKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringValue("2024-01-01T00:00:00")}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, "AWS Account Secret Key Looks Like a Date", resp.Diagnostics[0].Summary())
	_, hasPath = resp.Diagnostics[0].(diag.DiagnosticWithPath)
	require.False(t, hasPath, "the date-like secret diagnostic must not carry an attribute path")

	resp = &validator.StringResponse{}
	platformHubAwsAccountSecretKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("secret_key"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	for _, diagnostic := range resp.Diagnostics {
		require.NotEqual(t, diag.SeverityWarning, diagnostic.Severity())
	}
}

func TestPlatformHubAwsAccountDescriptionValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a description":            "none",
		"":                         "none", // the schema defaults it; an empty one is stored
		strings.Repeat("a", 10240): "none",
		" description":             "Padded AWS Account Description",
		"description ":             "Padded AWS Account Description",
		"\tdescription":            "Padded AWS Account Description",
		"   ":                      "Padded AWS Account Description",
		strings.Repeat("a", 10241): "AWS Account Description Too Long",
		strings.Repeat("🀄", 5121):  "AWS Account Description Too Long", // 10242 UTF-16 code units
		"2024-01-01T00:00:00":      "AWS Account Description Looks Like a Date",
		"2024-01-01":               "none",
	} {
		resp := &validator.StringResponse{}
		platformHubAwsAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubAwsAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubAwsAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}
