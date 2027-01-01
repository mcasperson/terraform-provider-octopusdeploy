package octopusdeploy_framework

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func servicenowAdversarialConfig(connections string) string {
	return "resource \"octopusdeploy_servicenow_integration_configuration\" \"test\" {\n  is_enabled = true\n  connections = [\n" + connections + "\n  ]\n}\n"
}

func servicenowConnection(name, baseURL string) string {
	return `{
      connection_name     = "` + name + `"
      base_url            = "` + baseURL + `"
      oauth_client_id     = "client-id"
      oauth_client_secret = "client-secret"
      username            = "octopus"
      user_password       = "password"
    }`
}

// Octopus stores every connection setting verbatim (measured on 2027.0.13669), so the plan must
// refuse the values that store and then fail every deployment, or send secrets to the wrong place.
func TestAccServiceNowIntegrationConfigurationAdversarialRefusals(t *testing.T) {
	parallelExclusive(t, "servicenow_integration_configuration")
	cases := map[string]string{
		"unparseable base_url":            servicenowAdversarialConfig(servicenowConnection("Production", "not-a-url")),
		"credentials in base_url":         servicenowAdversarialConfig(servicenowConnection("Production", "https://user:pass@example.service-now.com")),
		"query in base_url":               servicenowAdversarialConfig(servicenowConnection("Production", "https://example.service-now.com?q=1")),
		"blank connection name":           servicenowAdversarialConfig(servicenowConnection("", "https://example.service-now.com")),
		"padded connection name":          servicenowAdversarialConfig(servicenowConnection(" Production", "https://example.service-now.com")),
		"duplicate connection names":      servicenowAdversarialConfig(servicenowConnection("Production", "https://example.service-now.com") + ",\n" + servicenowConnection("Production", "https://other.service-now.com")),
		"padded username":                 servicenowAdversarialConfig(`{ connection_name = "Production", base_url = "https://example.service-now.com", username = " octopus" }`),
		"whitespace-only oauth_client_id": servicenowAdversarialConfig(`{ connection_name = "Production", base_url = "https://example.service-now.com", oauth_client_id = " " }`),
		"secret with line break":          servicenowAdversarialConfig(`{ connection_name = "Production", base_url = "https://example.service-now.com", oauth_client_secret = "client-secret\n" }`),
		"password with space":             servicenowAdversarialConfig(`{ connection_name = "Production", base_url = "https://example.service-now.com", user_password = "pass word" }`),
	}
	for name, config := range cases {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`(?i)(Invalid ServiceNow|unique|Invalid connections|Invalid oauth|Invalid password|Invalid.*secret)`),
				}},
			})
		})
	}
}

// Moving base_url to another server without naming the secrets would send the stored OAuth client
// secret and user password to the new server.
func TestAccServiceNowIntegrationConfigurationSecretMoveRefused(t *testing.T) {
	parallelExclusive(t, "servicenow_integration_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: servicenowAdversarialConfig(servicenowConnection("Production", "https://example.service-now.com"))},
			{
				Config: servicenowAdversarialConfig(`{
      connection_name = "Production"
      base_url        = "https://other.service-now.com"
      oauth_client_id = "client-id"
      username        = "octopus"
    }`),
				ExpectError: regexp.MustCompile(`(?i)another server.*does not name|would send the stored`),
			},
			{Config: "resource \"octopusdeploy_servicenow_integration_configuration\" \"test\" {\n  connections = []\n}\n"},
		},
	})
}
