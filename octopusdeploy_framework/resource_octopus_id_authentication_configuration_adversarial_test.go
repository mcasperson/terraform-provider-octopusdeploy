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
	"github.com/stretchr/testify/require"
)

const (
	octopusIDTestIssuer = "https://account.octopus.com"
	octopusIDTestOther  = "https://idp.example.org"
)

func octopusIDConfig(name string, lines ...string) string {
	return fmt.Sprintf("resource \"octopusdeploy_octopus_id_authentication_configuration\" %q {\n%s\n}\n", name, strings.Join(lines, "\n"))
}

// resetOctopusID writes the settings of a new Octopus Server with some changes, and puts back what was there after the
// test. A stored secret can't be put back.
func resetOctopusID(t *testing.T, changes map[string]any) schemas.ConfigurationSection {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "octopus_id_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	before["ClientSecret"] = map[string]any{"HasValue": false}
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })

	settings := map[string]any{
		"Id": section.ID, "IsEnabled": false, "Issuer": "", "ClientId": "",
		"ClientSecret":          map[string]any{"HasValue": false},
		"AllowAutoUserCreation": true, "AllowDynamicRegistration": false,
		"M2MClientId": nil, "M2MResourceServerIdentifier": nil, "M2MRegisteredAt": nil,
	}
	for name, value := range changes {
		settings[name] = value
	}
	require.NoError(t, writeConfigurationSection(octoClient, section, settings))
	return section
}

func testOctopusID(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func octopusIDError(message string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`))
}

// Octopus keeps the stored secret when a write names none, and sends it to the token endpoint discovered from the new
// issuer. The secret belongs to the server it was issued for, so moving the issuer to another one needs the secret
// named. Octopus ID patches octopus.com hosts with an "auth." prefix at run time, so account.octopus.com and
// auth.account.octopus.com are the same server and moving between them keeps the secret without naming it.
func TestAccOctopusIDSecretStaysWithItsServer(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetOctopusID(t, nil)
	issuer := func(value string) string { return fmt.Sprintf("issuer = %q", value) }
	holds := func(issuer string, secret string) resource.TestCheckFunc {
		return testConfigurationSectionAPI(section, map[string]string{"Issuer": issuer, "ClientSecret.HasValue": secret})
	}
	testOctopusID(t,
		// Store the secret with the default issuer.
		resource.TestStep{Config: octopusIDConfig("test", issuer(octopusIDTestIssuer), `client_secret = "first"`), Check: holds(octopusIDTestIssuer, "true")},
		// A different path on the same server: the secret is not sent anywhere else.
		resource.TestStep{Config: octopusIDConfig("test", issuer("https://account.octopus.com/other"), `client_secret = "first"`), Check: holds("https://account.octopus.com/other", "true")},
		// The "auth." prefix Octopus adds to octopus.com hosts is the same server, so the secret stays without naming it.
		resource.TestStep{Config: octopusIDConfig("test", issuer("https://auth.account.octopus.com")), Check: holds("https://auth.account.octopus.com", "true")},
		// Moving the secret to another server without naming it is refused, and leaves the settings alone.
		resource.TestStep{
			Config:      octopusIDConfig("test", issuer(octopusIDTestOther)),
			ExpectError: octopusIDError("the configuration does not name client_secret"),
		},
		resource.TestStep{
			PreConfig: func() { require.NoError(t, holds("https://auth.account.octopus.com", "true")(nil)) },
			Config:    octopusIDConfig("test", issuer(octopusIDTestOther), `client_secret = "second"`),
			Check:     holds(octopusIDTestOther, "true"),
		},
		// Naming an empty secret clears it, and a later move to the same server keeps it cleared.
		resource.TestStep{Config: octopusIDConfig("test", issuer(octopusIDTestIssuer), `client_secret = ""`), Check: holds(octopusIDTestIssuer, "false")},
		resource.TestStep{Config: octopusIDConfig("test", issuer(octopusIDTestOther)), Check: holds(octopusIDTestOther, "false")},
	)
}

// Octopus stores the issuer, the client ID and the client secret without checking them, so a value that is not a URL,
// or that holds white space or a URL character, is stored and then breaks every sign-in. All are refused while
// planning instead.
func TestAccOctopusIDRefusesUnusableValuesWhilePlanning(t *testing.T) {
	parallelExclusive(t, "authentication")
	refused := func(line string, message string) resource.TestStep {
		return resource.TestStep{Config: octopusIDConfig("test", line), PlanOnly: true, ExpectError: octopusIDError(message)}
	}
	resetOctopusID(t, nil)
	testOctopusID(t,
		refused(`issuer = "https://account.octopus.com?x=1"`, "Invalid Octopus ID issuer"),
		refused(`issuer = "https://account.octopus.com#frag"`, "Invalid Octopus ID issuer"),
		refused(`issuer = "https://account.octopus.com/.well-known/openid-configuration"`, "Invalid Octopus ID issuer"),
		refused(`issuer = "account.octopus.com"`, "Invalid Octopus ID issuer"),
		refused(`issuer = " https://account.octopus.com"`, "Invalid Octopus ID issuer"),
		refused(`issuer = "https://user:pass@account.octopus.com"`, "Invalid Octopus ID issuer"),
		refused(`client_id = "octopus&redirect_uri=https://evil.example"`, "Invalid Octopus ID client ID"),
		refused(`client_id = "octopus#x"`, "Invalid Octopus ID client ID"),
		refused(`client_id = "octopus id"`, "Invalid Octopus ID client ID"),
		refused(`client_secret = "secret\n"`, "Invalid Octopus ID client secret"),
		refused(`client_secret = "a b"`, "Invalid Octopus ID client secret"),
		// The same values without the defects apply.
		resource.TestStep{Config: octopusIDConfig("test", `issuer = "https://account.octopus.com"`, `client_id = "octopus"`, `client_secret = "secret"`)},
	)
}

func TestOctopusIDConfigurationValidators(t *testing.T) {
	section := configurationSectionByName(t, "octopus_id_authentication_configuration")
	for name, test := range map[string]struct{ accepted, warned, refused []string }{
		"issuer": {
			accepted: []string{"", octopusIDTestIssuer, "https://account.octopus.com", "https://account.octopus.com/", "https://account.octopus.com:8443/a", "https://auth.account.octopus.com", "https://[::1]/a"},
			warned:   []string{"http://account.octopus.com"},
			refused: []string{" ", " " + octopusIDTestIssuer, octopusIDTestIssuer + "\n", "account.octopus.com", "not a uri", "https://", "https:///x", "mailto:x@y", "javascript:alert(1)",
				"https://user:pass@account.octopus.com", "https://account.octopus.com?x=1", "https://account.octopus.com#frag", "https://account.octopus.com/a b", "https://account.octopus.com/.well-known/openid-configuration",
				"https://account.octopus.com/a\u200bb", "https://b\u00fccher.example/x", "https://account.octopus.com/a\tb"},
		},
		"client_id": {
			accepted: []string{"", "octopus", "00000000-0000-0000-0000-000000000001", "api://example"},
			refused:  []string{" ", "octopus\n", "octopus&redirect_uri=https://evil.example", "octopus#x", "a b", "a\tb", "ü"},
		},
		"client_secret": {
			accepted: []string{"", "abc~Q.8_-x"},
			refused:  []string{" ", "secret\n", "a b", "\u200bsecret"},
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

// The client secret is sent to the token endpoint of the issuer, converted for Auth0 on the way. The Auth0 conversion
// strips characters Auth0 does not allow, so a secret holding one is presented as a different secret. The validator
// refuses any secret that is not visible ASCII.
func TestOctopusIDClientSecretRefusesNonASCII(t *testing.T) {
	section := configurationSectionByName(t, "octopus_id_authentication_configuration")
	check := func(value string) validator.StringResponse {
		var response validator.StringResponse
		for _, v := range section.Field("client_secret").Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("client_secret"), ConfigValue: types.StringValue(value)}, &response)
		}
		return response
	}
	for _, value := range []string{"", "abc123", "abc~Q.8_-x", "P@ssw0rd!#%"} {
		require.Empty(t, check(value).Diagnostics, "%q", value)
	}
	for _, value := range []string{"secret\n", "secret\r\n", "a b", "a\tb", "\u200bsecret", "sécret", "secret\u00a0"} {
		require.True(t, check(value).Diagnostics.HasError(), "%q", value)
	}
}

// sameOctopusIDServer mirrors OctopusIDConfigurationStore.PatchIssuerForAuth0Migration: a host on octopus.com that does
// not already start with "auth." gets an "auth." prefix, so the two spellings reach the same token endpoint. Only the
// origin is compared, and a different host is another server.
func TestOctopusIDSameServerOrigin(t *testing.T) {
	same := configurationSectionByName(t, "octopus_id_authentication_configuration").SecretAddress.SameServer
	for _, pair := range [][2]string{
		{octopusIDTestIssuer, "https://auth.account.octopus.com"},
		{"https://auth.account.octopus.com", octopusIDTestIssuer},
		{octopusIDTestIssuer, "https://account.octopus.com:443/other"},
		{"https://account.octopus.com/x", "HTTPS://AUTH.account.octopus.com/y"},
		{"https://octopus.com", "https://auth.octopus.com"},
		{"https://sub.octopus.com", "https://auth.sub.octopus.com"},
		{"http://a.example", "http://a.example:80/"},
		{"", ""},
	} {
		require.True(t, same(pair[0], pair[1]), pair)
	}
	for _, pair := range [][2]string{
		{octopusIDTestIssuer, octopusIDTestOther},
		{octopusIDTestIssuer, "https://account.octopus.com.evil.example"},
		{"https://account.octopus.com", "http://account.octopus.com"},
		{"https://account.octopus.com:8443", "https://account.octopus.com"},
		{"https://a.example.com", "https://b.example.com"},
		{octopusIDTestIssuer, ""},
	} {
		require.False(t, same(pair[0], pair[1]), pair)
	}
}

func TestOctopusIDReview(t *testing.T) {
	section := configurationSectionByName(t, "octopus_id_authentication_configuration")
	defaults := map[string]any{"is_enabled": true, "issuer": octopusIDTestIssuer, "client_id": "octopus",
		"allow_auto_user_creation": true, "allow_dynamic_registration": false}
	const nobody = "Nobody can sign in"
	for name, test := range map[string]struct {
		changes  map[string]any
		expected string
	}{
		"complete":       {},
		"off":            {changes: map[string]any{"is_enabled": false, "issuer": "", "client_id": ""}},
		"no issuer":      {changes: map[string]any{"issuer": ""}, expected: nobody},
		"blank issuer":   {changes: map[string]any{"issuer": " "}, expected: nobody},
		"no client":      {changes: map[string]any{"client_id": " "}, expected: nobody},
		"client unknown": {changes: map[string]any{"client_id": nil}},
		"issuer unknown": {changes: map[string]any{"issuer": nil}},
	} {
		t.Run(name, func(t *testing.T) {
			settings := schemas.ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{}}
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
