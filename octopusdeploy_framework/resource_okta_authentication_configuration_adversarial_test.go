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
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

const (
	oktaTestIssuer  = "https://example.okta.com"
	oktaTestOther   = "https://evil.example.org"
	oktaTestClient  = "0oa000000000000000"
	oktaTestSecret1 = "okta-secret-one"
	oktaTestSecret2 = "okta-secret-two"
)

func oktaConfig(name string, lines ...string) string {
	return fmt.Sprintf("resource \"octopusdeploy_okta_authentication_configuration\" %q {\n%s\n}\n", name, strings.Join(lines, "\n"))
}

func oktaIssuer(value string) string {
	return fmt.Sprintf("issuer = %q", value)
}

// resetOkta writes the settings of a new Octopus Server with some changes, and puts back what was there after the
// test. A stored secret can't be put back.
func resetOkta(t *testing.T, changes map[string]any) schemas.ConfigurationSection {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "okta_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	before["ClientSecret"] = map[string]any{"HasValue": false}
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })

	settings := map[string]any{
		"Id": section.ID, "IsEnabled": false, "RoleClaimType": "groups", "UsernameClaimType": "preferred_username",
		"RequireEmailVerifiedClaim": true, "AllowAutoUserCreation": true,
		"ClientSecret": map[string]any{"HasValue": false},
	}
	for name, value := range changes {
		settings[name] = value
	}
	require.NoError(t, writeConfigurationSection(octoClient, section, settings))
	return section
}

func testOkta(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func oktaError(message string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`))
}

// Octopus keeps the stored secret when a write names none, and posts it to the token endpoint of the new issuer's
// well-known document, so moving the issuer to another server moves the secret there. Measured with two mock
// identity providers: after the move the sign-in posted client_secret to the mock on the new host. The secret
// belongs to the server it was issued for, so the move needs the secret named.
func TestAccOktaSecretStaysWithItsServer(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetOkta(t, nil)
	holds := func(issuer string, secret string) resource.TestCheckFunc {
		return testConfigurationSectionAPI(section, map[string]string{"Issuer": issuer, "ClientSecret.HasValue": secret})
	}
	testOkta(t,
		resource.TestStep{Config: oktaConfig("test", oktaIssuer(oktaTestIssuer), fmt.Sprintf("client_secret = %q", oktaTestSecret1)), Check: holds(oktaTestIssuer, "true")},
		// Another path on the same server: the secret is not sent anywhere else.
		resource.TestStep{Config: oktaConfig("test", oktaIssuer(oktaTestIssuer+"/other"), fmt.Sprintf("client_secret = %q", oktaTestSecret1)), Check: holds(oktaTestIssuer+"/other", "true")},
		resource.TestStep{
			Config:      oktaConfig("test", oktaIssuer(oktaTestOther)),
			ExpectError: oktaError("the configuration does not name client_secret"),
		},
		// The refused move above left the settings alone, so the stored secret is still there before this move.
		resource.TestStep{
			PreConfig: func() { require.NoError(t, holds(oktaTestIssuer+"/other", "true")(nil)) },
			Config:    oktaConfig("test", oktaIssuer(oktaTestOther), fmt.Sprintf("client_secret = %q", oktaTestSecret2)),
			Check:     holds(oktaTestOther, "true"),
		},
		resource.TestStep{Config: oktaConfig("test", oktaIssuer(oktaTestIssuer), `client_secret = ""`), Check: holds(oktaTestIssuer, "false")},
		resource.TestStep{Config: oktaConfig("test", oktaIssuer(oktaTestOther)), Check: holds(oktaTestOther, "false")},
	)
}

// Octopus stores the issuer, the client ID and the secret without checking them, and the values it accepts decide
// where the sign-in is sent and which tokens are trusted: it fetches <issuer>/.well-known/openid-configuration,
// appends the client ID to the address of the sign-in page without escaping it, and posts the secret to the token
// endpoint of the issuer. A padded claim name never matches a token. All are refused while planning instead.
func TestAccOktaRefusesUnusableValuesWhilePlanning(t *testing.T) {
	parallelExclusive(t, "authentication")
	refused := func(line string, message string) resource.TestStep {
		return resource.TestStep{Config: oktaConfig("test", line), PlanOnly: true, ExpectError: oktaError(message)}
	}
	resetOkta(t, nil)
	testOkta(t,
		refused(`issuer = "https://example.okta.com?x=1"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = "https://example.okta.com#frag"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = "not a url"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = " https://example.okta.com"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = "https://example.okta.com\n"`, "Invalid OpenID Connect issuer"),
		refused(`issuer = "https://example.okta.com/.well-known/openid-configuration"`, "Invalid OpenID Connect issuer"),
		refused(`client_id = "0oa1&redirect_uri=https://evil.example"`, "Invalid OpenID Connect client ID"),
		refused(`client_id = "0oa1#x"`, "Invalid OpenID Connect client ID"),
		refused(`client_id = " 0oa1 "`, "Invalid OpenID Connect client ID"),
		refused(`client_id = "0oa1\n"`, "Invalid OpenID Connect client ID"),
		refused(`client_secret = "secret\n"`, "Invalid OpenID Connect client secret"),
		refused(`client_secret = "sec ret"`, "Invalid OpenID Connect client secret"),
		refused(`username_claim_type = ""`, "cannot be an empty string"),
		refused(`username_claim_type = "preferred_username "`, "Invalid username claim type"),
		refused(`role_claim_type = "groups "`, "Invalid role claim type"),
		// The same values without the defects apply.
		resource.TestStep{
			Config: oktaConfig("test", oktaIssuer(oktaTestIssuer), fmt.Sprintf("client_id = %q", oktaTestClient), `client_secret = "secret"`),
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
		},
	)
}

// The plan of the issuer move that would send the stored secret to another server is not empty, and the apply of it
// is refused (TestAccOktaSecretStaysWithItsServer). The warning itself comes from the shared engine, so the shapes of
// the write it decides on are measured in TestOktaSecretAddressRefusesAMove.
func TestAccOktaPlanOfASecretMoveIsNotEmpty(t *testing.T) {
	parallelExclusive(t, "authentication")
	resetOkta(t, map[string]any{
		"Issuer": oktaTestIssuer, "ClientId": oktaTestClient,
		"ClientSecret": map[string]any{"HasValue": true, "NewValue": oktaTestSecret1},
	})
	testOkta(t,
		resource.TestStep{
			Config: oktaConfig("test", oktaIssuer(oktaTestIssuer), fmt.Sprintf("client_id = %q", oktaTestClient), fmt.Sprintf("client_secret = %q", oktaTestSecret1)),
		},
		resource.TestStep{
			Config:             oktaConfig("test", oktaIssuer(oktaTestOther), fmt.Sprintf("client_id = %q", oktaTestClient)),
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
	)
}

// The guard the engine runs for the section's SecretAddress, measured on the shapes of the write it decides on.
func TestOktaSecretAddressRefusesAMove(t *testing.T) {
	r := &configurationSectionResource{section: configurationSectionByName(t, "okta_authentication_configuration")}
	server := map[string]any{
		"Issuer":       oktaTestIssuer,
		"ClientSecret": map[string]any{"HasValue": true, "NewValue": nil},
	}
	configured := func(secret string) map[string]tftypes.Value {
		values := map[string]tftypes.Value{"issuer": tftypes.NewValue(tftypes.String, oktaTestOther)}
		if secret != "" {
			values["client_secret"] = tftypes.NewValue(tftypes.String, secret)
		}
		return values
	}

	// The move without naming the secret is refused, and the message names what Octopus would do.
	err := r.checkConfigurationSecretAddress(configured(""), server, oktaTestOther)
	require.Error(t, err)
	require.Contains(t, err.Error(), fmt.Sprintf("issuer changes from %s to %s", oktaTestIssuer, oktaTestOther))
	require.Contains(t, err.Error(), "the configuration does not name client_secret")

	// Naming the secret, or clearing it with "", gives Octopus the author's choice, so the move is allowed.
	require.NoError(t, r.checkConfigurationSecretAddress(configured("new-secret"), server, oktaTestOther))
	require.NoError(t, r.checkConfigurationSecretAddress(configured(""), server, ""))

	// A different path on the same server is not a move.
	require.NoError(t, r.checkConfigurationSecretAddress(configured(""), server, oktaTestIssuer+"/other"))

	// Nothing is stored to move.
	require.NoError(t, r.checkConfigurationSecretAddress(configured(""), map[string]any{
		"Issuer": oktaTestIssuer, "ClientSecret": map[string]any{"HasValue": false},
	}, oktaTestOther))
}

func TestOktaAuthenticationConfigurationValidators(t *testing.T) {
	section := configurationSectionByName(t, "okta_authentication_configuration")
	for name, test := range map[string]struct{ accepted, warned, refused []string }{
		"issuer": {
			accepted: []string{"", oktaTestIssuer, "https://example.okta.com", "https://example.okta.com/", "https://dev-123456.oktapreview.com", "https://[::1]/a"},
			warned:   []string{"http://example.okta.com"},
			refused: []string{" ", " " + oktaTestIssuer, oktaTestIssuer + "\n", "example.okta.com", "not a url", "https://", "https:///x", "mailto:x@y", "javascript:alert(1)",
				"https://user:pass@example.okta.com", "https://example.okta.com?x=1", "https://example.okta.com#frag", "https://example.okta.com/a b", "https://example.okta.com/.well-known/openid-configuration",
				"https://example.okta.com/a\u200bb", "https://b\u00fccher.example/x", "https://example.okta.com/a\tb"},
		},
		"client_id": {
			accepted: []string{"", oktaTestClient, "0oa1", "api://example"},
			refused:  []string{" ", "0oa1\n", "0oa1&redirect_uri=https://evil.example", "0oa1#x", "a b", "\u00fc"},
		},
		"client_secret": {
			accepted: []string{"", "abc~Q.8_-x"},
			refused:  []string{" ", "secret\n", "a b", "\u200bsecret"},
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
		require.NotEmpty(t, section.Field(name).Validators, "%s", name)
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

func TestOktaReview(t *testing.T) {
	section := configurationSectionByName(t, "okta_authentication_configuration")
	require.NotNil(t, section.Review)
	require.NotNil(t, section.SecretAddress)
	defaults := map[string]any{"is_enabled": true, "issuer": oktaTestIssuer, "client_id": oktaTestClient,
		"role_claim_type": "groups", "username_claim_type": "preferred_username", "require_email_verified_claim": true,
		"allow_auto_user_creation": true}
	const nobody, verified = "Nobody can sign in with Okta", "Octopus trusts email addresses"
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

func TestOktaSecretAddress(t *testing.T) {
	section := configurationSectionByName(t, "okta_authentication_configuration")
	require.NotNil(t, section.SecretAddress)
	require.Equal(t, "client_secret", section.SecretAddress.Secret)
	require.Equal(t, "issuer", section.SecretAddress.Address)
	same := section.SecretAddress.SameServer
	for _, pair := range [][2]string{
		{oktaTestIssuer, "https://example.okta.com:443/other"},
		{"https://example.okta.com/x", "HTTPS://Example.Okta.com/y"},
		{"http://a.example", "http://a.example:80/"},
	} {
		require.True(t, same(pair[0], pair[1]), pair)
	}
	for _, pair := range [][2]string{
		{oktaTestIssuer, oktaTestOther},
		{"https://example.okta.com", "https://example.okta.com.evil.example"},
		{"https://a.example", "http://a.example"},
		{"https://a.example:8443", "https://a.example"},
	} {
		require.False(t, same(pair[0], pair[1]), pair)
	}
}
