package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

func authenticationConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_authentication_configuration\" %q {\n%s\n}\n", name, body)
}

// testAuthentication starts from the settings of a new Octopus Server, runs the steps, and puts back what was there.
func testAuthentication(t *testing.T, steps ...resource.TestStep) {
	resetAuthentication(t)
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func resetAuthentication(t *testing.T) schemas.ConfigurationSection {
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "authentication_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })
	require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{
		"Id": section.ID, "TrustedRedirectUrls": []string{}, "SessionTimeoutInSeconds": 1200, "MaximumSessionDurationInSeconds": 1728000,
		"RememberMeEnabled": true, "UserApiKeysEnabled": true, "ApiKeyDefaultExpiryDays": 180, "ApiKeyMaxExpiryDays": 366,
	}))
	return section
}

func TestAccAuthenticationConfigurationRefusesUnsafeValuesWhilePlanning(t *testing.T) {
	parallelExclusive(t, "authentication")
	refused := func(body string, message string) resource.TestStep {
		return resource.TestStep{
			Config: authenticationConfig("test", body), PlanOnly: true,
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`)),
		}
	}
	testAuthentication(t,
		refused(`trusted_redirect_urls = ["https://"]`, "it has no host"),
		refused(`trusted_redirect_urls = ["https://a.example.com/", null]`, "must not contain null elements"),
		refused(`cookie_domain = "example.com\n"`, "must be a domain name"),
		refused(`oidc_configuration_settings = { oidc_issuer_url = "not a url" }`, "Invalid OIDC issuer URL"),
		refused(`session_timeout_in_seconds = 299`, "must be between 300 and 2147483647"),
		refused(`maximum_session_duration_in_seconds = 2147483648`, "must be between 300 and 2147483647"),
		refused(`api_key_default_expiry_days = 0`, "must be between 1 and 1096"),
		refused(`api_key_max_expiry_days = 1097`, "must be between 1 and 1096"),
		refused("session_timeout_in_seconds = 600\nmaximum_session_duration_in_seconds = 500", "must not be larger than maximum_session_duration_in_seconds"),
		refused("api_key_default_expiry_days = 100\napi_key_max_expiry_days = 50", "must not be larger than api_key_max_expiry_days"),
		resource.TestStep{Config: authenticationConfig("test", `cookie_domain = ""`)},
	)
}

// Octopus applied the other settings of a write that it refused, so they took effect although the apply failed.
func TestAccAuthenticationConfigurationRefusedValuesTakeNoEffect(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "authentication_configuration")
	unchanged := map[string]string{"TrustedRedirectUrls": "[]", "UserApiKeysEnabled": "true", "ApiKeyDefaultExpiryDays": "180", "ApiKeyMaxExpiryDays": "366"}
	testAuthentication(t,
		resource.TestStep{
			// The maximum of 366 days is only known to Octopus.
			Config:      authenticationConfig("test", "trusted_redirect_urls = [\"https://a.example.com/\"]\nuser_api_keys_enabled = false\napi_key_default_expiry_days = 1000"),
			ExpectError: regexp.MustCompile(`api_key_max_expiry_days|API\s+key\s+maximum\s+expiry\s+days`),
		},
		resource.TestStep{
			Config: authenticationConfig("test", "remember_me_enabled = true"),
			Check:  testConfigurationSectionAPI(section, unchanged),
		},
	)
}

// The provider cannot foresee every refusal, so it also puts the settings back after one.
func TestAccConfigurationSectionPutsBackWhatARefusedWriteChanged(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := resetAuthentication(t)
	section.Ordered = nil
	configured := &configurationSectionResource{Config: &Config{Client: octoClient}, section: section}

	objectType := section.GetResourceSchema().Type().TerraformType(context.Background()).(tftypes.Object)
	attributes := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		attributes[name] = tftypes.NewValue(attributeType, nil)
	}
	// Octopus applies this one before it checks the duration.
	attributes["auto_login_enabled"] = tftypes.NewValue(tftypes.Bool, true)
	attributes["maximum_session_duration_in_seconds"] = tftypes.NewValue(tftypes.Number, big.NewFloat(400))
	config := tftypes.NewValue(objectType, attributes)

	_, err := configured.write(context.Background(), config, config, objectType)
	require.ErrorContains(t, err, "Maximum session duration cannot be lower than session timeout")
	require.NoError(t, testConfigurationSectionAPI(section, map[string]string{
		"AutoLoginEnabled": "false", "MaximumSessionDurationInSeconds": "1728000", "SessionTimeoutInSeconds": "1200",
	})(nil))
}

// Both resources applied, and undid each other in every apply.
func TestAccAuthenticationConfigurationInTwoResources(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "authentication_configuration")
	testAuthentication(t,
		resource.TestStep{
			Config: authenticationConfig("a", `trusted_redirect_urls = ["https://a.example.com/"]`) +
				authenticationConfig("b", `trusted_redirect_urls = ["https://b.example.com/"]`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`another\s+resource\s+gives\s+trusted_redirect_urls\s+a\s+different\s+value`),
		},
		resource.TestStep{
			Config: authenticationConfig("a", "remember_me_enabled = false\nsession_timeout_in_seconds = 600") +
				authenticationConfig("b", "remember_me_enabled = false\ncookie_domain = \"example.com\""),
			Check: testConfigurationSectionAPI(section, map[string]string{
				"RememberMeEnabled": "false", "SessionTimeoutInSeconds": "600", "CookieDomain": "example.com",
			}),
		},
	)
}

// Removing a setting plans nothing, so the plan has to say that it stays in effect.
func TestAccAuthenticationConfigurationRemembersWhatItManaged(t *testing.T) {
	parallelExclusive(t, "authentication")
	section := configurationSectionByName(t, "authentication_configuration")
	testAuthentication(t,
		resource.TestStep{Config: authenticationConfig("test", `trusted_redirect_urls = ["https://a.example.com/"]`)},
		resource.TestStep{
			Config: authenticationConfig("test", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_authentication_configuration.test", plancheck.ResourceActionNoop),
			}},
			Check: testConfigurationSectionAPI(section, map[string]string{"TrustedRedirectUrls": "[https://a.example.com/]"}),
		},
	)
}

func TestConfigurationRemovedSettings(t *testing.T) {
	fields := []schemas.ConfigurationField{
		{Name: "text", Kind: schemas.ConfigurationString},
		{Name: "object", Kind: schemas.ConfigurationObject, Fields: []schemas.ConfigurationField{{Name: "url", Kind: schemas.ConfigurationString}}},
	}
	object := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"url": tftypes.String}}
	root := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"text": tftypes.String, "object": object}}
	configured := func(text any, nested any) map[string]tftypes.Value {
		settings, err := configurationConfiguredSettings(fields, tftypes.NewValue(root, map[string]tftypes.Value{
			"text": tftypes.NewValue(tftypes.String, text), "object": tftypes.NewValue(object, nested),
		}))
		require.NoError(t, err)
		return settings
	}
	before := []string{"object.url", "text"}

	require.Equal(t, before, configurationRemovedSettings(before, configured(nil, nil)))
	require.Empty(t, configurationRemovedSettings(before, configured("", map[string]tftypes.Value{"url": tftypes.NewValue(tftypes.String, "")})))
	require.Empty(t, configurationRemovedSettings(before, configured(tftypes.UnknownValue, tftypes.UnknownValue)))
	require.Equal(t, []string{"object.url"}, configurationRemovedSettings(before, configured("x", map[string]tftypes.Value{"url": tftypes.NewValue(tftypes.String, nil)})))
}

func TestAuthenticationConfigurationValidators(t *testing.T) {
	attributes := configurationSectionByName(t, "authentication_configuration").GetResourceSchema().Attributes
	field := configurationSectionByName(t, "authentication_configuration").Field
	cookie := attributes["cookie_domain"].(resourceSchema.StringAttribute).Validators
	issuer := attributes["oidc_configuration_settings"].(resourceSchema.SingleNestedAttribute).Attributes["oidc_issuer_url"].(resourceSchema.StringAttribute).Validators

	for _, test := range []struct {
		validators []validator.String
		accepted   []string
		warned     []string
		refused    []string
	}{
		{
			validators: field("trusted_redirect_urls").Validators,
			accepted:   []string{"https://octopus.example.com/", "http://octopus:8080/app", "https://[::1]/", "https://xn--bcher-kva.example/"},
			warned:     []string{"https://octopus.example.com", "https://octopus.example.com:443", "https://octopus.example.com?a", "HTTPS://octopus.example.com/", "https://Octopus.example.com/"},
			refused: []string{"h", "/", "~/", "https://", "https:///x", "https://:443/", "//octopus.example.com/", "\u200b", "\u00ad", "https://\u200b", "https://b\u00fccher.example/",
				" https://octopus.example.com/", "https://octopus.example.com/\n", "https://a@octopus.example.com/", "https://*.example.com/", "javascript:alert(1)", "2024-01-01T00:00:00Z"},
		},
		{
			validators: cookie,
			accepted:   []string{"", "example.com", ".example.com", "localhost", "192.0.2.1", "xn--bcher-kva.example", "a_b.example.com"},
			refused: []string{"  ", "example.com\n", "https://example.com", "example.com:8081", "example.com/", "example.com; SameSite=None", "example.com, a", "b\u00fccher.example",
				"*.example.com", "example.com.", "-a.example.com", "a..b", ".", strings.Repeat("a.", 126) + "aaa"},
		},
		{
			validators: issuer,
			accepted:   []string{"", "https://sso.example.com", "https://sso.example.com/octopus/", "http://octopus:8080"},
			refused:    []string{"  ", "not a url", "ftp://x", "https://", "https://sso.example.com ", "https://a:b@sso.example.com", "https://sso.example.com/?a=b", "https://sso.example.com/#a"},
		},
	} {
		check := func(value string) validator.StringResponse {
			var response validator.StringResponse
			for _, v := range test.validators {
				v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("test"), ConfigValue: types.StringValue(value)}, &response)
			}
			return response
		}
		require.NotEmpty(t, test.validators)
		for _, value := range test.accepted {
			require.Empty(t, check(value).Diagnostics, "%q", value)
		}
		for _, value := range test.warned {
			response := check(value)
			require.False(t, response.Diagnostics.HasError(), "%q", value)
			require.NotEmpty(t, response.Diagnostics, "%q", value)
		}
		for _, value := range test.refused {
			require.True(t, check(value).Diagnostics.HasError(), "%q", value)
		}
	}
}
