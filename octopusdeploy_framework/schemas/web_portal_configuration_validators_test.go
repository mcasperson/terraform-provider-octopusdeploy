package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// The web portal settings end up in the headers of every response and in the address a request is attributed to, and
// Octopus stores most of them without checking. These are the values the checks accept and the ones they refuse.

func checkWebPortalString(t *testing.T, v validator.String, value types.String) []string {
	t.Helper()
	var response validator.StringResponse
	v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("security"), ConfigValue: value}, &response)
	var problems []string
	for _, diagnostic := range response.Diagnostics.Errors() {
		problems = append(problems, diagnostic.Detail())
	}
	return problems
}

func TestCorsWhitelistValidator(t *testing.T) {
	v := corsWhitelistValidator{}

	for _, value := range []string{
		"",
		"*",
		"https://dashboard.example.com",
		"https://a.example.com,https://b.example.com",
		"HTTPS://Dashboard.Example.com",
		"https://dashboard.example.com:8443",
		"http://10.0.0.1:8080",
	} {
		require.Emptyf(t, checkWebPortalString(t, v, types.StringValue(value)), "%q", value)
	}

	problems := map[string]string{
		"https://a.example.com, https://b.example.com": "white space around it",
		"https://exa mple.com":                         "white space inside it",
		"https://a.example.com,,https://b.example.com": "is empty",
		"https://a.example.com,":                       "is empty",
		"* ,https://a.example.com":                     "", // the first entry is `*` with white space, refused for that
		"https://*.example.com":                        "holds a wildcard",
		"https://example.com/":                         "has a path",
		"https://example.com/app":                      "has a path",
		"https://example.com?a=b":                      "has a query",
		"banana":                                       "does not start with http:// or https://",
		"ftp://example.com":                            "does not start with http:// or https://",
		"https://example.com:443":                      "names the default port",
		"http://example.com:80":                        "names the default port",
		"https://example.com:99999":                    "is not a number between 1 and 65535",
		"https://user:pass@example.com":                "user name or password",
		"https://example.com\r\nX-Injected: 1":         "line break or a control character",
		"https://example.com\t":                        "line break or a control character",
	}
	for value, want := range problems {
		problems := checkWebPortalString(t, v, types.StringValue(value))
		require.Lenf(t, problems, 1, "%q", value)
		if want != "" {
			require.Containsf(t, problems[0], want, "%q", value)
		}
	}
}

func TestReferrerPolicyValidator(t *testing.T) {
	v := referrerPolicyValidator{}

	for _, value := range []string{
		"",
		"no-referrer",
		"strict-origin-when-cross-origin",
		"No-Referrer",
		"UNSAFE-URL",
	} {
		require.Emptyf(t, checkWebPortalString(t, v, types.StringValue(value)), "%q", value)
	}

	for _, value := range []string{
		"banana",
		"no-referrer ",
		" no-referrer",
		"no-referrer; script-src *",
		"no-referrer\r\nX-Injected: 1",
		"strict-origin-when-cross",
	} {
		problems := checkWebPortalString(t, v, types.StringValue(value))
		require.Lenf(t, problems, 1, "%q", value)
		require.Containsf(t, problems[0], "not a policy a browser knows", "%q", value)
	}
}

func TestXFrameOptionAllowFromValidator(t *testing.T) {
	v := xFrameOptionAllowFromValidator{}

	for _, value := range []string{
		"",
		"*",
		"https://dashboard.example.com",
		"https://dashboard.example.com:8443",
		"http://10.0.0.1",
	} {
		require.Emptyf(t, checkWebPortalString(t, v, types.StringValue(value)), "%q", value)
	}

	problems := map[string]string{
		`https://example.com"; default-src *; script-src evil.com`: "quote or a semicolon",
		"https://example.com; default-src *":                       "quote or a semicolon",
		"https://example.com https://evil.com":                     "a single URI",
		" https://example.com":                                     "a single URI",
		"https://example.com ":                                     "a single URI",
		"https://exam ple.com":                                     "a single URI",
		"https://example.com\r\nX-Injected: 1":                     "line break or a control character",
		"https://*.example.com":                                    "holds a wildcard",
		"https://example.com/":                                     "has a path",
		"banana":                                                   "does not start with http:// or https://",
		"/etc/passwd":                                              "does not start with http:// or https://",
	}
	for value, want := range problems {
		problems := checkWebPortalString(t, v, types.StringValue(value))
		require.Lenf(t, problems, 1, "%q", value)
		require.Containsf(t, problems[0], want, "%q", value)
	}
}

func TestTrustedProxyValidator(t *testing.T) {
	v := trustedProxyValidator{}

	for _, value := range []string{
		"10.0.0.1",
		"10.0.0.0/8",
		"192.168.0.0/16",
		"::1",
		"::1/128",
		"2001:db8::/32",
	} {
		require.Emptyf(t, checkWebPortalString(t, v, types.StringValue(value)), "%q", value)
	}

	for _, value := range []string{
		"not-an-ip",
		"example.com",
		"*",
		"999.1.1.1",
		"10.0.0.0/33",
		"10.0.0.0/8 ",
		" 10.0.0.0/8",
		"10.0.0.0/8\t",
		"10.0.0.1/330",
		"",
		"10.0.0.0/8,10.1.0.0/16",
	} {
		problems := checkWebPortalString(t, v, types.StringValue(value))
		require.Lenf(t, problems, 1, "%q", value)
		require.Containsf(t, problems[0], "not an IP address or a network", "%q", value)
	}
}

// The plan warns about the two settings that are valid on their own and open the server together: a CORS whitelist of
// `*`, which lets any website read responses with the sign-in of the visitor, and an allow-from URI that Octopus reads
// only while x_frame_options is `None`, or as `*` reads as removing the framing protection altogether.
func TestReviewWebPortalSettings(t *testing.T) {
	settings := func(values map[string]any) ConfigurationSettings {
		s := ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{}}
		for name, value := range values {
			s.Values[name] = value
			s.Named[name] = true
		}
		return s
	}

	require.Empty(t, reviewWebPortalSettings(settings(map[string]any{
		"security.cors_whitelist": "https://dashboard.example.com",
	})))
	require.Empty(t, reviewWebPortalSettings(ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{}}))

	warnings := reviewWebPortalSettings(settings(map[string]any{
		"security.cors_whitelist": "*",
	}))
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "every origin")

	warnings = reviewWebPortalSettings(settings(map[string]any{
		"security.x_options.x_frame_option_allow_from": "*",
		"security.x_options.x_frame_options":           "None",
	}))
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "removes the framing protection")

	warnings = reviewWebPortalSettings(settings(map[string]any{
		"security.x_options.x_frame_option_allow_from": "https://dashboard.example.com",
		"security.x_options.x_frame_options":           "Deny",
	}))
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "is not read")

	warnings = reviewWebPortalSettings(settings(map[string]any{
		"security.x_options.x_frame_option_allow_from": "https://dashboard.example.com",
		"security.x_options.x_frame_options":           "None",
	}))
	require.Empty(t, warnings)
}
