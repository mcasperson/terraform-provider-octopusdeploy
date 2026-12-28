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

// Octopus stores the hosted domain without checking it, adds it to the sign-in address unescaped as the hd parameter,
// and compares the token's hd claim with it case-sensitively. These are the values the check accepts and the ones it
// refuses, each refused for the failure it causes.

func checkHostedDomain(t *testing.T, v validator.String, value string) []string {
	t.Helper()
	var response validator.StringResponse
	v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("hosted_domain"), ConfigValue: types.StringValue(value)}, &response)
	var problems []string
	for _, diagnostic := range response.Diagnostics.Errors() {
		problems = append(problems, diagnostic.Detail())
	}
	return problems
}

func TestGoogleWorkspaceHostedDomainValidator(t *testing.T) {
	v := googleWorkspaceHostedDomainValidator{}

	for _, value := range []string{
		"",
		"example.com",
		"mail.example.co.uk",
		"123.example.com",
		"xn--bcher-kva.com",
	} {
		require.Emptyf(t, checkHostedDomain(t, v, value), "%q", value)
	}

	problems := map[string]string{
		"Example.COM": "upper-case",
		"example.com&redirect_uri=https://evil.example.com": "&",
		"example.com#frag": "#",
		"example.com?x=1":  "?",
		"example.com/path": "/",
		"example com":      `" "`,
		" example.com ":    `" "`,
		"exámple.com":      "á",
		"example.com\n":    `"\n"`,
	}
	for value, want := range problems {
		got := checkHostedDomain(t, v, value)
		require.Lenf(t, got, 1, "%q", value)
		require.Truef(t, strings.Contains(got[0], want), "%q: %s", value, got[0])
	}
}

func TestReviewGoogleWorkspaceSettings(t *testing.T) {
	settings := func(values map[string]any, named ...string) ConfigurationSettings {
		names := map[string]bool{}
		for _, name := range named {
			names[name] = true
		}
		return ConfigurationSettings{Values: values, Named: names}
	}

	require.Empty(t, reviewGoogleWorkspaceSettings(settings(map[string]any{"is_enabled": false, "hosted_domain": ""})))

	warnings := reviewGoogleWorkspaceSettings(settings(map[string]any{"is_enabled": true, "issuer": "https://accounts.google.com", "client_id": "x.apps.googleusercontent.com", "hosted_domain": ""}))
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "Nobody can sign in")
	require.Contains(t, warnings[0].Detail, "hosted_domain")

	warnings = reviewGoogleWorkspaceSettings(settings(map[string]any{"is_enabled": true, "issuer": "", "client_id": "", "hosted_domain": ""}))
	require.Len(t, warnings, 3)

	warnings = reviewGoogleWorkspaceSettings(settings(map[string]any{"is_enabled": true, "issuer": "https://accounts.google.com", "client_id": "x.apps.googleusercontent.com", "hosted_domain": "example.com", "require_email_verified_claim": false}))
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "nobody verified")

	require.Empty(t, reviewGoogleWorkspaceSettings(settings(map[string]any{"is_enabled": true, "issuer": "https://accounts.google.com", "client_id": "x.apps.googleusercontent.com", "hosted_domain": "example.com", "require_email_verified_claim": true})))

	// Off in Octopus but named by the configuration: the author knows, so no warning.
	require.Empty(t, reviewGoogleWorkspaceSettings(settings(map[string]any{"is_enabled": true, "issuer": "https://accounts.google.com", "client_id": "x.apps.googleusercontent.com", "hosted_domain": "example.com", "require_email_verified_claim": false}, "require_email_verified_claim")))
}
