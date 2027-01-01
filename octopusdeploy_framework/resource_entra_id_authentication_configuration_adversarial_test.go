package octopusdeploy_framework

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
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
	entraIDTestTenant = "https://login.microsoftonline.com/00000000-0000-0000-0000-00000000000a"
	entraIDTestClient = "00000000-0000-0000-0000-00000000000b"
)

func entraIDConfig(name string, lines ...string) string {
	return fmt.Sprintf("resource \"octopusdeploy_entra_id_authentication_configuration\" %q {\n%s\n}\n", name, strings.Join(lines, "\n"))
}

// resetEntraID writes the settings of a new Octopus Server with some changes, and puts back what was there after the test.
// A stored secret can't be put back.
func resetEntraID(t *testing.T, changes map[string]any) schemas.ConfigurationSection {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "entra_id_authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	before["ClientSecret"] = map[string]any{"HasValue": false}
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })

	settings := map[string]any{
		"Id": section.ID, "IsEnabled": false, "RoleClaimType": "roles", "AllowAutoUserCreation": true, "ScimEnabled": false,
		"RequireEmailDomainVerifiedClaim": true, "ClientSecret": map[string]any{"HasValue": false},
	}
	for name, value := range changes {
		settings[name] = value
	}
	require.NoError(t, writeConfigurationSection(octoClient, section, settings))
	return section
}

func testEntraID(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func entraIDError(message string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`))
}

// Automatic user creation is on by default, so SCIM alone is refused. Octopus had then already stored the secret of the
// refused configuration in its cache, and the provider made it permanent when it put the other settings back.
func TestAccEntraIDRefusedWriteIsNeverSent(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetEntraID(t, map[string]any{"Issuer": entraIDTestTenant, "ClientId": entraIDTestClient})
	unchanged := testConfigurationSectionAPI(section, map[string]string{
		"Issuer": entraIDTestTenant, "ClientSecret.HasValue": "false", "AllowAutoUserCreation": "true", "ScimEnabled": "false",
	})
	testEntraID(t,
		resource.TestStep{
			Config:      entraIDConfig("test", `client_secret = "refused"`, `scim_enabled = true`),
			ExpectError: entraIDError("leaves allow_auto_user_creation out, and it is on in Octopus"),
		},
		resource.TestStep{
			PreConfig:   func() { require.NoError(t, unchanged(nil)) },
			Config:      entraIDConfig("test", "scim_enabled = true", "allow_auto_user_creation = true"),
			PlanOnly:    true,
			ExpectError: entraIDError("must not both be true"),
		},
		resource.TestStep{
			Config: entraIDConfig("test", "scim_enabled = true", "allow_auto_user_creation = false"),
			Check:  testConfigurationSectionAPI(section, map[string]string{"AllowAutoUserCreation": "false", "ScimEnabled": "true"}),
		},
		// Octopus sets both at once, so one apply can swap them.
		resource.TestStep{
			Config: entraIDConfig("test", "scim_enabled = false", "allow_auto_user_creation = true"),
			Check:  testConfigurationSectionAPI(section, map[string]string{"AllowAutoUserCreation": "true", "ScimEnabled": "false"}),
		},
	)
}

// Octopus keeps the stored secret, and sent it to the server of the new issuer.
func TestAccEntraIDSecretStaysWithItsServer(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetEntraID(t, nil)
	issuer := func(value string) string { return fmt.Sprintf("issuer = %q", value) }
	holds := func(issuer string, secret string) resource.TestCheckFunc {
		return testConfigurationSectionAPI(section, map[string]string{"Issuer": issuer, "ClientSecret.HasValue": secret})
	}
	moved := "https://sts.windows.net/00000000-0000-0000-0000-00000000000a/"
	testEntraID(t,
		resource.TestStep{Config: entraIDConfig("test", issuer(entraIDTestTenant), `client_secret = "first"`), Check: holds(entraIDTestTenant, "true")},
		// Another name of the same service.
		resource.TestStep{Config: entraIDConfig("test", issuer(moved)), Check: holds(moved, "true")},
		resource.TestStep{
			Config:      entraIDConfig("test", issuer("https://sso.example.com/tenant")),
			ExpectError: entraIDError("the configuration does not name client_secret"),
		},
		resource.TestStep{
			PreConfig: func() { require.NoError(t, holds(moved, "true")(nil)) },
			Config:    entraIDConfig("test", issuer("https://sso.example.com/tenant"), `client_secret = "second"`),
			Check:     holds("https://sso.example.com/tenant", "true"),
		},
		resource.TestStep{Config: entraIDConfig("test", issuer(entraIDTestTenant), `client_secret = ""`), Check: holds(entraIDTestTenant, "false")},
		resource.TestStep{Config: entraIDConfig("test", issuer("https://sso.example.com/tenant")), Check: holds("https://sso.example.com/tenant", "false")},
	)
}

func TestAccEntraIDShowsWhatChangedInOctopus(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetEntraID(t, nil)
	lines := []string{fmt.Sprintf("issuer = %q", entraIDTestTenant), `client_secret = "secret"`}
	expected := map[string]string{"Issuer": entraIDTestTenant, "ClientSecret.HasValue": "true"}
	// Older versions of Octopus do not have this setting.
	server, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	if _, found := server["RequireEmailDomainVerifiedClaim"]; found {
		lines = append(lines, "require_email_domain_verified_claim = true")
		expected["RequireEmailDomainVerifiedClaim"] = "true"
	}
	config := entraIDConfig("test", lines...)
	testEntraID(t,
		resource.TestStep{Config: config},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{
					"Id": section.ID, "IsEnabled": false, "Issuer": "https://sso.example.com/other", "ClientSecret": map[string]any{"HasValue": false}, "RequireEmailDomainVerifiedClaim": false,
				}))
			},
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_entra_id_authentication_configuration.test", plancheck.ResourceActionUpdate),
			}},
			Check: testConfigurationSectionAPI(section, expected),
		},
	)
}

// Octopus ignored the setting, and Terraform reported an inconsistent result after the other settings were written.
func TestEntraIDRefusesASettingThatOctopusDoesNotHave(t *testing.T) {
	section := configurationSectionByName(t, "entra_id_authentication_configuration")
	server := map[string]any{"Issuer": nil, "IsEnabled": false}
	configured := func(name string, value any) map[string]tftypes.Value {
		var kind tftypes.Type = tftypes.String
		if _, isBool := value.(bool); isBool {
			kind = tftypes.Bool
		}
		return map[string]tftypes.Value{name: tftypes.NewValue(kind, value)}
	}
	for _, value := range []bool{true, false} {
		err := checkConfigurationSettingsExist(section, configured("require_email_domain_verified_claim", value), server)
		require.ErrorContains(t, err, "does not have the setting require_email_domain_verified_claim")
	}
	require.ErrorContains(t, checkConfigurationSettingsExist(section, configured("client_id", "x"), server), "client_id")
	require.NoError(t, checkConfigurationSettingsExist(section, configured("client_id", ""), server))
	require.NoError(t, checkConfigurationSettingsExist(section, configured("issuer", entraIDTestTenant), server))
	require.NoError(t, checkConfigurationSettingsExist(section, configured("is_enabled", true), server))
}

func TestAccEntraIDRefusesUnusableValuesWhilePlanning(t *testing.T) {
	parallelExclusive(t, "authentication")
	refused := func(line string, message string) resource.TestStep {
		return resource.TestStep{Config: entraIDConfig("test", line), PlanOnly: true, ExpectError: entraIDError(message)}
	}
	resetEntraID(t, nil)
	testEntraID(t,
		refused(`issuer = "00000000-0000-0000-0000-00000000000a"`, "it is only an ID"),
		refused(`client_id = "00000000-0000-0000-0000-00000000000b\n"`, "Invalid Microsoft Entra ID client ID"),
		refused(`client_secret = "secret\n"`, "Invalid Microsoft Entra ID client secret"),
		refused(`role_claim_type = "groups "`, "Invalid role claim type"),
		resource.TestStep{Config: entraIDConfig("test", `issuer = ""`, `client_id = ""`, `client_secret = ""`, `role_claim_type = ""`)},
		resource.TestStep{Config: entraIDConfig("test", `role_claim_type = "roles"`)},
	)
}

// The accepted issuers are ones for which Octopus offers the sign-in, and it was asked about each of the others too.
func TestEntraIDConfigurationValidators(t *testing.T) {
	section := configurationSectionByName(t, "entra_id_authentication_configuration")
	tenant := "https://login.microsoftonline.com/00000000-0000-0000-0000-00000000000a"
	for name, test := range map[string]struct{ accepted, warned, refused []string }{
		"issuer": {
			accepted: []string{"", tenant, tenant + "/", tenant + "/v2.0", "https://login.microsoftonline.us/example.com", "https://sso.example.com:8443/a", "https://[::1]/a", "https://a.example/%20"},
			warned: []string{strings.Replace(tenant, "https", "http", 1), "https://login.microsoftonline.com", "https://login.microsoftonline.com/v2.0", "https://login.microsoftonline.com/common",
				"https://LOGIN.microsoftonline.com/Common/v2.0", "https://login.microsoftonline.com/organizations", "https://login.microsoftonline.com/consumers/"},
			refused: []string{" ", "00000000-0000-0000-0000-00000000000a", tenant + "\n", " " + tenant, "login.microsoftonline.com/x", "https://", "https:///x", "mailto:x@y", "javascript:alert(1)", "https://a:b@a.example/",
				"https://a.example/{tenant}", "https://a.example/x|y", "https://a.example/<x>", "https://a.example/[x]", "https://a.example/^", "https://a.example/\u200b", "https://b\u00fccher.example/x",
				"https://a.example/%zz", "https://a..example/x", "https://a.example:99999/", tenant + "?a", tenant + "#a", tenant + "/.well-known/openid-configuration", "https://a.example\\x"},
		},
		"client_id": {
			accepted: []string{"", entraIDTestClient},
			warned:   []string{strings.ToUpper(entraIDTestClient), "octopus"},
			refused:  []string{" ", entraIDTestClient + "\n", "x&redirect_uri=https://a.example", "a b", "api://x", "\u00fc", "a%20"},
		},
		"client_secret": {
			accepted: []string{"", "abc~Q.8_-x"},
			refused:  []string{" ", "secret\n", "a b", "\u200bsecret"},
		},
		"role_claim_type": {
			accepted: []string{"", "roles", "groups", "Department", "http://schemas.example.com/claims/role"},
			warned:   []string{"Groups", "ROLES"},
			refused:  []string{" ", "groups ", "\tgroups", "groups\n", "gr\u200boups"},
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

func TestEntraIDSameServer(t *testing.T) {
	same := configurationSectionByName(t, "entra_id_authentication_configuration").SecretAddress.SameServer
	for _, pair := range [][2]string{
		{entraIDTestTenant, "HTTPS://LOGIN.microsoftonline.com:443/other/v2.0"},
		{entraIDTestTenant, "https://sts.windows.net/x/"},
		{"https://a.example/x", "https://a.example:443/y"},
	} {
		require.True(t, same(pair[0], pair[1]), pair)
	}
	for _, pair := range [][2]string{
		{entraIDTestTenant, strings.Replace(entraIDTestTenant, "https", "http", 1)},
		{entraIDTestTenant, "https://login.microsoftonline.us/x"},
		{entraIDTestTenant, "https://login.microsoftonline.com.a.example/x"},
		{entraIDTestTenant, "https://login.microsoftonline.com:8443/x"},
		{"https://a.example/x", "https://b.example/x"},
	} {
		require.False(t, same(pair[0], pair[1]), pair)
	}
}

func TestEntraIDReview(t *testing.T) {
	section := configurationSectionByName(t, "entra_id_authentication_configuration")
	defaults := map[string]any{"is_enabled": true, "issuer": entraIDTestTenant, "client_id": entraIDTestClient, "role_claim_type": "groups",
		"require_email_domain_verified_claim": true, "allow_auto_user_creation": false, "scim_enabled": false}
	const verified, scim, nobody, groups = "Octopus trusts email addresses", "SCIM stays on", "Nobody can sign in", "Users in many groups"
	for name, test := range map[string]struct {
		changes  map[string]any
		named    string
		expected string
	}{
		"complete":                      {},
		"off":                           {changes: map[string]any{"is_enabled": false, "issuer": "", "require_email_domain_verified_claim": false}},
		"SCIM without sign-in":          {changes: map[string]any{"is_enabled": false, "scim_enabled": true}, expected: scim},
		"SCIM with sign-in":             {changes: map[string]any{"scim_enabled": true}},
		"SCIM, sign-in unknown":         {changes: map[string]any{"is_enabled": nil, "scim_enabled": true}},
		"no issuer":                     {changes: map[string]any{"issuer": ""}, expected: nobody},
		"no client":                     {changes: map[string]any{"client_id": " "}, expected: nobody},
		"client unknown":                {changes: map[string]any{"client_id": nil}},
		"unverified email in Octopus":   {changes: map[string]any{"require_email_domain_verified_claim": false}, expected: verified},
		"unverified email on purpose":   {changes: map[string]any{"require_email_domain_verified_claim": false}, named: "require_email_domain_verified_claim"},
		"slash":                         {changes: map[string]any{"issuer": entraIDTestTenant + "/"}, expected: groups},
		"v2.0":                          {changes: map[string]any{"issuer": entraIDTestTenant + "/v2.0"}, expected: groups},
		"v2.0 with roles":               {changes: map[string]any{"issuer": entraIDTestTenant + "/v2.0", "role_claim_type": "roles"}},
		"cloud that Octopus never asks": {changes: map[string]any{"issuer": "https://login.microsoftonline.us/x"}, expected: groups},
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
			require.Len(t, warnings, 1)
			require.Contains(t, warnings[0].Summary, test.expected)
		})
	}
}

// Octopus never returns the old secret, so the provider can only say that it is gone.
func TestAccConfigurationSectionReportsASecretItCannotPutBack(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetEntraID(t, nil)
	r := &configurationSectionResource{Config: &Config{Client: octoClient}, section: section}
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	body, err := expandConfigurationSection(section, tftypes.Value{}, before)
	require.NoError(t, err)
	body["ClientId"], body["AllowAutoUserCreation"], body["ScimEnabled"] = "refused", true, true
	body["ClientSecret"] = map[string]any{"HasValue": true, "NewValue": "refused"}

	refused := writeConfigurationSection(octoClient, section, body)
	var apiError *core.APIError
	require.True(t, errors.As(refused, &apiError))
	err = r.restoreConfigurationSection(before, body, refused)
	require.ErrorContains(t, err, "has probably replaced the stored client_secret")
	require.NoError(t, testConfigurationSectionAPI(section, map[string]string{"ClientId": ""})(nil))
}
