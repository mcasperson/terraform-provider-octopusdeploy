package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	azureOIDCAccountResourceName = "octopusdeploy_azure_openid_connect.test"

	usGovernmentEndpoints = `
  authentication_endpoint   = "https://login.microsoftonline.us/"
  resource_manager_endpoint = "https://management.usgovcloudapi.net/"`
)

// azureOIDCAccountHCL describes an account next to an environment and a tenant. The attributes are HCL.
func azureOIDCAccountHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}
resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}
resource "octopusdeploy_azure_openid_connect" "test" {
  depends_on      = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  name            = %[1]q
  application_id  = "3E2B1C9A-77D4-4F0A-9D2E-6A4B1C0F5E11"
  subscription_id = "a5c0e7d2-2b98-4f47-98b0-3f6d9e2b7c50"
  tenant_id       = "b1f4d67a-3c58-4e1d-9a06-72c8e4b91d3f"
  %[2]s
}
`, name, strings.Join(attributes, "\n  "))
}

func azureOIDCAccountTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureOIDCAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func azureOIDCAccountAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(azureOIDCAccountResourceName, action)}, checks...)}
}

func saveAzureOIDCAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(azureOIDCAccountResourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

// An update wrote the limits of the plan, and so opened an account that was limited after it.
func TestAccAzureOIDCAccountUpdateKeepsTheLimitsItDoesNotName(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	holds := func(mode string, environments int, tenants int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			held := octopusDocument(t, "accounts/"+id, nil)
			if held["TenantedDeploymentParticipation"] != mode || len(held["EnvironmentIds"].([]any)) != environments || len(held["TenantIds"].([]any)) != tenants {
				return fmt.Errorf("Octopus holds %v, %v and %v", held["TenantedDeploymentParticipation"], held["EnvironmentIds"], held["TenantIds"])
			}
			return nil
		}
	}
	azureOIDCAccountTest(t,
		resource.TestStep{Config: azureOIDCAccountHCL(name), Check: saveAzureOIDCAccountID(&id)},
		resource.TestStep{
			Config: azureOIDCAccountHCL(name, `description = "one"`),
			ConfigPlanChecks: azureOIDCAccountAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				limitAwsOIDCAccount(t, name, id)
				return nil
			})),
			Check: holds("Tenanted", 1, 1),
		},
		// Octopus refuses Tenanted without tenants, so the mode has to follow the list.
		resource.TestStep{Config: azureOIDCAccountHCL(name, `tenants = []`), Check: holds("Untenanted", 1, 0)},
		// The mode could not be reached while Octopus held tenants.
		resource.TestStep{
			PreConfig: func() { limitAwsOIDCAccount(t, name, id) },
			Config:    azureOIDCAccountHCL(name, `tenanted_deployment_participation = "Untenanted"`),
			Check:     holds("Untenanted", 1, 0),
		},
		resource.TestStep{Config: azureOIDCAccountHCL(name, `environments = []`), Check: holds("Untenanted", 0, 0)},
	)
}

// The environment stayed in the state when the configuration left it out, and Octopus then refused every
// update without the endpoints. Changes of the audience were not shown, and an update removed the claims.
func TestAccAzureOIDCAccountShowsWhatChangedInOctopus(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	isReset := func(*terraform.State) error {
		held := octopusDocument(t, "accounts/"+id, nil)
		if held["Audience"] != "api://AzureADTokenExchange" || len(held["CustomClaims"].(map[string]any)) != 0 {
			return fmt.Errorf("Octopus holds the audience %v and the claims %v", held["Audience"], held["CustomClaims"])
		}
		for _, field := range []string{"AzureEnvironment", "ActiveDirectoryEndpointBaseUri", "ResourceManagementEndpointBaseUri"} {
			if text, _ := held[field].(string); text != "" {
				return fmt.Errorf("Octopus holds %q for %s", text, field)
			}
		}
		return nil
	}
	steps := []resource.TestStep{
		{
			Config: azureOIDCAccountHCL(name, `azure_environment = "AzureUSGovernment"`, usGovernmentEndpoints, `custom_claims = { team = "a" }`),
			Check: resource.ComposeTestCheckFunc(saveAzureOIDCAccountID(&id), func(*terraform.State) error {
				if claims := octopusDocument(t, "accounts/"+id, nil)["CustomClaims"].(map[string]any); claims["team"] != "a" {
					return fmt.Errorf("Octopus holds the claims %v", claims)
				}
				return nil
			}),
		},
		{Config: azureOIDCAccountHCL(name), ConfigPlanChecks: azureOIDCAccountAction(plancheck.ResourceActionUpdate), Check: isReset},
	}
	for _, change := range []map[string]any{
		{"Audience": "api://other"},
		{"CustomClaims": map[string]any{"team": "b"}},
		{"AzureEnvironment": "AzureChinaCloud", "ActiveDirectoryEndpointBaseUri": "https://a.example/", "ResourceManagementEndpointBaseUri": "https://b.example/"},
	} {
		steps = append(steps, resource.TestStep{
			PreConfig: func() {
				octopusDocument(t, "accounts/"+id, func(document map[string]any) {
					for field, value := range change {
						document[field] = value
					}
				})
			},
			Config:           azureOIDCAccountHCL(name),
			ConfigPlanChecks: azureOIDCAccountAction(plancheck.ResourceActionUpdate),
			Check:            isReset,
		})
	}
	// Octopus takes a blank audience for its default, and trims the texts.
	azureOIDCAccountTest(t, append(steps, resource.TestStep{
		Config:           azureOIDCAccountHCL(name, `audience = " "`),
		ConfigPlanChecks: azureOIDCAccountAction(plancheck.ResourceActionNoop),
	})...)
}

// A blank environment was dropped, which left an account for every environment.
func TestAccAzureOIDCAccountRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for _, refused := range [][2]string{
		{"must not be blank", `environments = [""]`},
		{"must not be blank", `execution_subject_keys = [""]`},
		{`is\s+Untenanted`, "tenanted_deployment_participation = \"Untenanted\"\n tenants = [octopusdeploy_tenant.test.id]"},
		{`is\s+Tenanted`, `tenanted_deployment_participation = "Tenanted"`},
		{"cannot be used", `custom_claims = { sub = "a" }`},
		{"looks like a date", `audience = "2024-01-01T00:00:00Z"`},
		{"Missing required argument", `azure_environment = "AzureUSGovernment"`},
		{"cannot be used", `authentication_endpoint = "https://login.microsoftonline.com/?a=1"`},
		{"cannot be used", `resource_manager_endpoint = "https://management.azure.com/#a"`},
	} {
		steps = append(steps, resource.TestStep{Config: azureOIDCAccountHCL(name, refused[1]), PlanOnly: true, ExpectError: regexp.MustCompile(refused[0])})
	}
	// A value that is only known during the apply is checked again.
	steps = append(steps, resource.TestStep{
		Config:      azureOIDCAccountHCL(name, `environments = [terraform_data.test.output]`) + "resource \"terraform_data\" \"test\" {\n  input = \"\"\n}\n",
		ExpectError: regexp.MustCompile("must not be blank"),
	})
	azureOIDCAccountTest(t, append(steps, resource.TestStep{Config: azureOIDCAccountHCL(name)})...)
}

// The replacement in another space was created without the limits that only Octopus held, and
// an account in another space could not be imported.
func TestAccAzureOIDCAccountInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	moved := fmt.Sprintf("space_id = %q", space.ID)
	azureOIDCAccountTest(t,
		resource.TestStep{Config: azureOIDCAccountHCL(name), Check: saveAzureOIDCAccountID(&id)},
		resource.TestStep{
			PreConfig:   func() { limitAwsOIDCAccount(t, name, id) },
			Config:      azureOIDCAccountHCL(name, moved),
			ExpectError: regexp.MustCompile("would\\s+lose"),
		},
		resource.TestStep{
			Config:           azureOIDCAccountHCL(name, moved, `environments = []`, `tenants = []`, `tenant_tags = []`),
			ConfigPlanChecks: azureOIDCAccountAction(plancheck.ResourceActionReplace),
			Check:            resource.ComposeTestCheckFunc(saveAzureOIDCAccountID(&id), resource.TestCheckResourceAttr(azureOIDCAccountResourceName, "space_id", space.ID)),
		},
		resource.TestStep{
			ResourceName:      azureOIDCAccountResourceName,
			ImportState:       true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return space.ID + ":" + id, nil },
			ImportStateVerify: true,
			// the configuration writes it in upper case, and Octopus answers lower case
			ImportStateVerifyIgnore: []string{"application_id"},
		},
	)
}
