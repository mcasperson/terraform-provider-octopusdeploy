package schemas

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPlatformHubGcpAccountNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my account":                    "none",
		"my-account_1.2":                "none",
		"ünïcode account":               "none",
		strings.Repeat("a", 200):        "none",
		strings.Repeat("🀄", 100):        "none", // 200 UTF-16 code units
		"":                              "Blank GCP Account Name",
		"   ":                           "Blank GCP Account Name",
		"\n":                            "Blank GCP Account Name",
		" my account":                   "Padded GCP Account Name",
		"my account ":                   "Padded GCP Account Name",
		"\nmy account":                  "Padded GCP Account Name",
		"my account\t":                  "Padded GCP Account Name",
		strings.Repeat("a", 201):        "GCP Account Name Too Long",
		strings.Repeat("🀄", 101):        "GCP Account Name Too Long", // 202 UTF-16 code units
		"all":                           "Reserved GCP Account Name",
		"ALL":                           "Reserved GCP Account Name",
		"All":                           "Reserved GCP Account Name",
		"2024-01-01T00:00:00":           "GCP Account Name Looks Like a Date",
		"2024-01-01T00:00:00Z":          "GCP Account Name Looks Like a Date",
		"2024-01-01T00:00:00.123+01:00": "GCP Account Name Looks Like a Date",
		"/Date(1704067200000)/":         "GCP Account Name Looks Like a Date",
		"2024-01-01":                    "none", // not a date and time to Octopus's reader
		"account-2024-01-01":            "none", // only a whole date-like text is rewritten
		"2024-01-01T00:00:00extra":      "none", // not a whole date-like text
	} {
		resp := &validator.StringResponse{}
		platformHubGcpAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	platformHubGcpAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGcpAccountNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestPlatformHubGcpAccountDescriptionValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a description":            "none",
		"":                         "none", // the schema defaults it; an empty one is stored
		strings.Repeat("a", 10240): "none",
		" description":             "Padded GCP Account Description",
		"description ":             "Padded GCP Account Description",
		"\tdescription":            "Padded GCP Account Description",
		"   ":                      "Padded GCP Account Description",
		strings.Repeat("a", 10241): "GCP Account Description Too Long",
		strings.Repeat("🀄", 5121):  "GCP Account Description Too Long", // 10242 UTF-16 code units
		"2024-01-01T00:00:00":      "GCP Account Description Looks Like a Date",
		"2024-01-01":               "none",
	} {
		resp := &validator.StringResponse{}
		platformHubGcpAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	resp := &validator.StringResponse{}
	platformHubGcpAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	platformHubGcpAccountDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

// The key is the base64 encoding of a service account key file: Octopus's account
// test base64-decodes it (Convert.FromBase64String, verified on .NET 10: padding is
// required, white space around the text is ignored) and reads the result as JSON. A
// blank key stores and the account test then fails; a date-like key is stored in
// another form; a raw JSON key - what the example used to write - stores and fails
// every account test with an internal error.
func TestPlatformHubGcpAccountJsonKeyValidator(t *testing.T) {
	keyFile := `{"type":"service_account","project_id":"my-project"}`
	encoded := base64.StdEncoding.EncodeToString([]byte(keyFile))

	for value, expected := range map[string]string{
		encoded:             "none",
		encoded + "\n":      "none", // file() leaves a line break; the decoders ignore white space
		" " + encoded + " ": "none",
		base64.URLEncoding.EncodeToString([]byte(keyFile)): "none",
		"":                    "Blank GCP Account json_key",
		"   ":                 "Blank GCP Account json_key",
		"\n":                  "Blank GCP Account json_key",
		"2024-01-01T00:00:00": "GCP Account json_key Looks Like a Date",
		// A text that is not a date and time to Octopus's reader is still checked
		// as a base64 key, so it warns unless it decodes to a key file.
		"2024-01-01":                       "The json_key is not the base64 encoding of a service account key file",
		keyFile:                            "The json_key is not the base64 encoding of a service account key file",
		strings.Repeat("not base64!!", 10): "The json_key is not the base64 encoding of a service account key file",
		base64.StdEncoding.EncodeToString([]byte("not json at all")): "The json_key is not the base64 encoding of a service account key file",
		strings.TrimRight(encoded, "="):                              "The json_key is not the base64 encoding of a service account key file", // unpadded base64 is refused by the decoders
	} {
		resp := &validator.StringResponse{}
		platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, firstDiagnosticSummary(resp), "%q", value)
	}

	// A blank key and a date-like key are errors, everything else about the key is a
	// warning, and none of the diagnostics carries an attribute path or the key
	// itself: Terraform prints the line of the configuration for a diagnostic with a
	// path, and that line holds the key.
	resp := &validator.StringResponse{}
	platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringValue("   ")}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, diag.SeverityError, resp.Diagnostics[0].Severity())
	_, hasPath := resp.Diagnostics[0].(diag.DiagnosticWithPath)
	require.False(t, hasPath, "the blank key diagnostic must not carry an attribute path")
	require.NotContains(t, resp.Diagnostics[0].Summary()+resp.Diagnostics[0].Detail(), "   ")

	resp = &validator.StringResponse{}
	platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringValue("2024-01-01T00:00:00")}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, diag.SeverityError, resp.Diagnostics[0].Severity())
	_, hasPath = resp.Diagnostics[0].(diag.DiagnosticWithPath)
	require.False(t, hasPath, "the date-like key diagnostic must not carry an attribute path")
	require.NotContains(t, resp.Diagnostics[0].Summary()+resp.Diagnostics[0].Detail(), "2024-01-01T00:00:00")

	resp = &validator.StringResponse{}
	platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringValue(keyFile)}, resp)
	require.Len(t, resp.Diagnostics, 1)
	require.Equal(t, diag.SeverityWarning, resp.Diagnostics[0].Severity())
	_, hasPath = resp.Diagnostics[0].(diag.DiagnosticWithPath)
	require.False(t, hasPath, "the not-base64 warning must not carry an attribute path")
	require.NotContains(t, resp.Diagnostics[0].Summary()+resp.Diagnostics[0].Detail(), keyFile)

	resp = &validator.StringResponse{}
	platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringValue(encoded)}, resp)
	require.False(t, resp.Diagnostics.HasError())
	require.Equal(t, 0, resp.Diagnostics.WarningsCount())

	// Unknown and null values are answered by the framework at apply time, not here.
	resp = &validator.StringResponse{}
	platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	require.Equal(t, 0, resp.Diagnostics.WarningsCount())
	resp = &validator.StringResponse{}
	platformHubGcpAccountJsonKeyValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("json_key"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	require.Equal(t, 0, resp.Diagnostics.WarningsCount())
}

func TestPlatformHubGcpAccountKeyDecodesToJSON(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(`{"a":1}`))
	for value, expected := range map[string]bool{
		encoded:                  true,
		encoded + "\n":           true,
		" " + encoded + " ":      true,
		encoded[:len(encoded)-2]: false, // unpadded base64 is refused by the decoders
		base64.StdEncoding.EncodeToString([]byte(`not json`)): false,
		"":                   false,
		`{"a":1}`:            false,
		"!!!!not base64!!!!": false,
	} {
		require.Equal(t, expected, platformHubGcpAccountKeyDecodesToJSON(value), "%q", value)
	}
}
