package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

const (
	genericOIDCTestIssuer = "https://sso.example.com/tenant"
	genericOIDCTestOther  = "https://idp.example.org/tenant"
)

func genericOIDCConfig(name string, lines ...string) string {
	return fmt.Sprintf("resource \"octopusdeploy_generic_oidc_authentication_configuration\" %q {\n%s\n}\n", name, strings.Join(lines, "\n"))
}

// resetGenericOIDC writes the settings of a new Octopus Server with some changes, and puts back what was there after
// the test. A stored secret can't be put back.
func resetGenericOIDC(t *testing.T, changes map[string]any) schemas.ConfigurationSection {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "generic_oidc_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	before["ClientSecret"] = map[string]any{"HasValue": false}
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })

	settings := map[string]any{
		"Id": section.ID, "IsEnabled": false, "RoleClaimType": "groups", "UsernameClaimType": "preferred_username",
		"Scopes": []any{"openid", "profile", "email", "groups"}, "RequireEmailVerifiedClaim": true,
		"RequireEmailDomainVerifiedClaim": false, "AllowAutoUserCreation": true,
		"ClientSecret": map[string]any{"HasValue": false},
	}
	for name, value := range changes {
		settings[name] = value
	}
	require.NoError(t, writeConfigurationSection(octoClient, section, settings))
	return section
}

func testGenericOIDC(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func genericOIDCError(message string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`))
}

// Octopus keeps the stored secret when a write names none, and sends it to the server of the new issuer. The secret
// belongs to the server it was issued for, so moving the issuer to another one needs the secret named.
func TestAccGenericOIDCSecretStaysWithItsServer(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetGenericOIDC(t, nil)
	issuer := func(value string) string { return fmt.Sprintf("issuer = %q", value) }
	holds := func(issuer string, secret string) resource.TestCheckFunc {
		return testConfigurationSectionAPI(section, map[string]string{"Issuer": issuer, "ClientSecret.HasValue": secret})
	}
	testGenericOIDC(t,
		resource.TestStep{Config: genericOIDCConfig("test", issuer(genericOIDCTestIssuer), `client_secret = "first"`), Check: holds(genericOIDCTestIssuer, "true")},
		// Another path on the same server: the secret is not sent anywhere else.
		resource.TestStep{Config: genericOIDCConfig("test", issuer("https://sso.example.com/other"), `client_secret = "first"`), Check: holds("https://sso.example.com/other", "true")},
		resource.TestStep{
			Config:      genericOIDCConfig("test", issuer(genericOIDCTestOther)),
			ExpectError: genericOIDCError("the configuration does not name client_secret"),
		},
		resource.TestStep{
			PreConfig: func() { require.NoError(t, holds("https://sso.example.com/other", "true")(nil)) },
			Config:    genericOIDCConfig("test", issuer(genericOIDCTestOther), `client_secret = "second"`),
			Check:     holds(genericOIDCTestOther, "true"),
		},
		resource.TestStep{Config: genericOIDCConfig("test", issuer(genericOIDCTestIssuer), `client_secret = ""`), Check: holds(genericOIDCTestIssuer, "false")},
		resource.TestStep{Config: genericOIDCConfig("test", issuer(genericOIDCTestOther)), Check: holds(genericOIDCTestOther, "false")},
	)
}

// Octopus refuses a write whose scopes do not contain openid, profile and email with a 500, splits an element at
// every space, and drops a blank one, so the settings end with a different list than the configuration names. It
// refuses a display name and a resource it cannot use the same way. All are refused while planning instead.
func TestAccGenericOIDCRefusesUnusableValuesWhilePlanning(t *testing.T) {
	parallelExclusive(t, "authentication")
	refused := func(line string, message string) resource.TestStep {
		return resource.TestStep{Config: genericOIDCConfig("test", line), PlanOnly: true, ExpectError: genericOIDCError(message)}
	}
	resetGenericOIDC(t, nil)
	testGenericOIDC(t,
		refused(`scopes = ["openid", "profile"]`, "must contain"),
		refused(`scopes = []`, "must contain"),
		refused(`scopes = ["OpenID", "profile", "email"]`, "must contain"),
		refused(`scopes = ["openid profile email"]`, "must not contain white space"),
		refused(`scopes = ["openid", ""]`, "must not have an empty element"),
		refused(`scopes = ["openid", "pro\"file", "email"]`, "only letters, numbers"),
		refused(`display_name = "Bad!Name"`, "Invalid OpenID Connect display name"),
		refused(`resource = "not a uri"`, "Invalid OpenID Connect resource"),
		refused(`resource = "https://x.example/a&foo=bar"`, "Invalid OpenID Connect resource"),
		refused(`resource = "javascript:alert(1)"`, "Invalid OpenID Connect resource"),
		refused(`client_id = "octopus&redirect_uri=https://evil.example"`, "Invalid OpenID Connect client ID"),
		refused(`client_id = "octopus\n"`, "Invalid OpenID Connect client ID"),
		refused(`client_secret = "secret\n"`, "Invalid OpenID Connect client secret"),
		refused(`issuer = "https://sso.example.com?x=1"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = " https://sso.example.com"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = "sso.example.com"`, "Invalid OpenID Connect issuer"),
		refused(`username_claim_type = ""`, "cannot be an empty string"),
		refused(`role_claim_type = "groups "`, "Invalid role claim type"),
		// The same values without the defects apply.
		resource.TestStep{Config: genericOIDCConfig("test", `issuer = "https://sso.example.com"`, `client_id = "octopus"`, `client_secret = "secret"`, `scopes = ["openid", "profile", "email", "groups"]`)},
	)
}

// The scopes are stored as one text and read back by splitting at every space, so a scope with characters that
// survive that round trip has to come back exactly as it was written, duplicates and the order included.
func TestAccGenericOIDCScopesRoundTrip(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetGenericOIDC(t, nil)
	list := `["openid", "profile", "email", "groups", "a!b#c", "urn:x:y", "groups"]`
	testGenericOIDC(t,
		resource.TestStep{
			Config: genericOIDCConfig("test", fmt.Sprintf("scopes = %s", list)),
			Check:  testConfigurationSectionAPI(section, map[string]string{"Scopes": "[openid,profile,email,groups,a!b#c,urn:x:y,groups]"}),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
		},
	)
}

func TestGenericOIDCConfigurationValidators(t *testing.T) {
	section := configurationSectionByName(t, "generic_oidc_authentication_configuration")
	for name, test := range map[string]struct{ accepted, warned, refused []string }{
		"issuer": {
			accepted: []string{"", genericOIDCTestIssuer, "https://sso.example.com", "https://sso.example.com/", "https://sso.example.com:8443/a", "https://[::1]/a"},
			warned:   []string{"http://sso.example.com"},
			refused: []string{" ", " " + genericOIDCTestIssuer, genericOIDCTestIssuer + "\n", "sso.example.com", "not a uri", "https://", "https:///x", "mailto:x@y", "javascript:alert(1)",
				"https://user:pass@sso.example.com", "https://sso.example.com?x=1", "https://sso.example.com#frag", "https://sso.example.com/a b", "https://sso.example.com/.well-known/openid-configuration",
				"https://sso.example.com/a\u200bb", "https://b\u00fccher.example/x", "https://sso.example.com/a\tb"},
		},
		"client_id": {
			accepted: []string{"", "octopus", "00000000-0000-0000-0000-000000000001", "api://example"},
			refused:  []string{" ", "octopus\n", "octopus&redirect_uri=https://evil.example", "octopus#x", "a b", "\u00fc"},
		},
		"client_secret": {
			accepted: []string{"", "abc~Q.8_-x"},
			refused:  []string{" ", "secret\n", "a b", "\u200bsecret"},
		},
		"display_name": {
			accepted: []string{"", "Company SSO", "SSO 2024", "Bücher-SSO"},
			refused:  []string{"Bad!Name", "SSO_x", "SSO/x", "SSO(x)", "SSO\tname"},
		},
		"resource": {
			accepted: []string{"", "https://graph.example.com/common/user.read", "https://x.example:8443/a?b=1"},
			refused:  []string{"not a uri", "javascript:alert(1)", "https://x.example/a&foo=bar", "https://x.example#frag", " ", "sso.example.com", "https://user:pass@x.example", "https://x.example/a\u200bb"},
		},
		"role_claim_type": {
			accepted: []string{"", "groups", "roles", "Department", "http://schemas.example.com/claims/role"},
			refused:  []string{" ", "groups ", "\tgroups", "groups\n", "gr\u200boups"},
		},
		"username_claim_type": {
			accepted: []string{"preferred_username", "email"},
			refused:  []string{"", " ", "username ", "user\u200bname"},
		},
	} {
		check := func(value string) validator.StringResponse {
			var response validator.StringResponse
			for _, v := range section.Field(name).Validators {
				v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(name), ConfigValue: types.StringValue(value)}, &response)
			}
			return response
		}
		require.NotEmpty(t, section.Field(name).Validators)
		for _, value := range test.accepted {
			require.Empty(t, check(value).Diagnostics, "%s %q", name, value)
		}
		for _, value := range test.warned {
			require.Zero(t, check(value).Diagnostics.ErrorsCount(), "%s %q", name, value)
			require.NotZero(t, check(value).Diagnostics.WarningsCount(), "%s %q", name, value)
		}
		for _, value := range test.refused {
			require.True(t, check(value).Diagnostics.HasError(), "%s %q", name, value)
		}
	}
}

func TestGenericOIDCScopeValidator(t *testing.T) {
	section := configurationSectionByName(t, "generic_oidc_authentication_configuration")
	check := func(value string) validator.StringResponse {
		var response validator.StringResponse
		for _, v := range section.Field("scopes").Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("scopes"), ConfigValue: types.StringValue(value)}, &response)
		}
		return response
	}
	for _, value := range []string{"openid", "profile", "email", "groups", "a!b#c", "urn:x:y", "openid%20"} {
		require.Empty(t, check(value).Diagnostics, "%q", value)
	}
	for _, value := range []string{"", " ", "openid profile", "pro\"file", "openid\t", "\u00fc"} {
		require.True(t, check(value).Diagnostics.HasError(), "%q", value)
	}
}

func TestGenericOIDCSameServerOrigin(t *testing.T) {
	same := configurationSectionByName(t, "generic_oidc_authentication_configuration").SecretAddress.SameServer
	for _, pair := range [][2]string{
		{genericOIDCTestIssuer, "https://sso.example.com:443/other"},
		{"https://sso.example.com/x", "HTTPS://SSO.example.com/y"},
		{"http://a.example", "http://a.example:80/"},
	} {
		require.True(t, same(pair[0], pair[1]), pair)
	}
	for _, pair := range [][2]string{
		{genericOIDCTestIssuer, genericOIDCTestOther},
		{"https://a.example", "http://a.example"},
		{"https://a.example:8443", "https://a.example"},
		{"https://a.example.com", "https://b.example.com"},
		{"https://a.example.com.evil.example", "https://a.example.com"},
	} {
		require.False(t, same(pair[0], pair[1]), pair)
	}
}

func TestGenericOIDCReview(t *testing.T) {
	section := configurationSectionByName(t, "generic_oidc_authentication_configuration")
	defaults := map[string]any{"is_enabled": true, "issuer": genericOIDCTestIssuer, "client_id": "octopus",
		"role_claim_type": "groups", "username_claim_type": "preferred_username", "require_email_verified_claim": true,
		"require_email_domain_verified_claim": false, "allow_auto_user_creation": true}
	const nobody, verified = "Nobody can sign in", "Octopus trusts email addresses"
	for name, test := range map[string]struct {
		changes  map[string]any
		named    string
		expected string
	}{
		"complete":                    {},
		"off":                         {changes: map[string]any{"is_enabled": false, "issuer": "", "client_id": "", "require_email_verified_claim": false}},
		"no issuer":                   {changes: map[string]any{"issuer": ""}, expected: nobody},
		"no client":                   {changes: map[string]any{"client_id": " "}, expected: nobody},
		"client unknown":              {changes: map[string]any{"client_id": nil}},
		"issuer unknown":              {changes: map[string]any{"issuer": nil}},
		"unverified email in Octopus": {changes: map[string]any{"require_email_verified_claim": false}, expected: verified},
		"unverified email on purpose": {changes: map[string]any{"require_email_verified_claim": false}, named: "require_email_verified_claim"},
	} {
		t.Run(name, func(t *testing.T) {
			settings := schemas.ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{test.named: true}}
			for setting, value := range defaults {
				settings.Values[setting] = value
			}
			for setting, value := range test.changes {
				settings.Values[setting] = value
			}
			warnings := section.Review(settings)
			if test.expected == "" {
				require.Empty(t, warnings)
				return
			}
			require.NotEmpty(t, warnings)
			require.Contains(t, warnings[0].Summary, test.expected)
		})
	}
}
