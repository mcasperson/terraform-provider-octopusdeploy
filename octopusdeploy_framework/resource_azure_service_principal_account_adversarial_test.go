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

const azureServicePrincipalResourceName = "octopusdeploy_azure_service_principal.test"

// azureServicePrincipalHCL describes an account next to an environment and a tenant. The attributes are HCL.
func azureServicePrincipalHCL(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}
resource "octopusdeploy_tenant" "test" {
  name = %[1]q
}
resource "octopusdeploy_azure_service_principal" "test" {
  depends_on      = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  name            = %[1]q
  application_id  = "3e2b1c9a-77d4-4f0a-9d2e-6a4b1c0f5e11"
  subscription_id = "a5c0e7d2-2b98-4f47-98b0-3f6d9e2b7c50"
  tenant_id       = "b1f4d67a-3c58-4e1d-9a06-72c8e4b91d3f"
  %[2]s
}
`, name, strings.Join(attributes, "\n  "))
}

const azureServicePrincipalPassword = `password = "Password01!"`

func azureServicePrincipalTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func azureServicePrincipalAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(azureServicePrincipalResourceName, action)}, checks...)}
}

func saveAzureServicePrincipalID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(azureServicePrincipalResourceName, "id", func(value string) error {
		*id = value
		return nil
	})
}

// An update wrote the limits of the plan, and so opened an account that was limited after it.
func TestAccAzureServicePrincipalUpdateKeepsTheLimitsItDoesNotName(t *testing.T) {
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
	azureServicePrincipalTest(t,
		resource.TestStep{Config: azureServicePrincipalHCL(name, azureServicePrincipalPassword), Check: saveAzureServicePrincipalID(&id)},
		resource.TestStep{
			Config: azureServicePrincipalHCL(name, azureServicePrincipalPassword, `description = "one"`),
			ConfigPlanChecks: azureServicePrincipalAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				limitAwsOIDCAccount(t, name, id)
				return nil
			})),
			Check: holds("Tenanted", 1, 1),
		},
		// Octopus refuses Tenanted without tenants, so the mode has to follow the list.
		resource.TestStep{
			Config: azureServicePrincipalHCL(name, azureServicePrincipalPassword, `description = "one"`, `tenants = []`),
			Check:  holds("Untenanted", 1, 0),
		},
	)
}

// A blank environment was dropped, which left an account for every environment. A password
// that looks like a date was stored as another text.
func TestAccAzureServicePrincipalRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for _, refused := range [][]string{
		{"must not be blank", azureServicePrincipalPassword, `environments = [""]`},
		{"must not be blank", `password = " "`},
		{`password looks like a\s+date`, `password = "2024-01-01T00:00:00Z"`},
		{`is\s+Untenanted`, azureServicePrincipalPassword, "tenanted_deployment_participation = \"Untenanted\"\n tenants = [octopusdeploy_tenant.test.id]"},
		{`is\s+Tenanted`, azureServicePrincipalPassword, `tenanted_deployment_participation = "Tenanted"`},
		{"looks like a date", azureServicePrincipalPassword, `description = "2024-01-01T00:00:00Z"`},
		{"cannot be used", azureServicePrincipalPassword, `authentication_endpoint = "https://login.microsoftonline.com/?a=1"`},
		{"cannot be used", azureServicePrincipalPassword, `resource_manager_endpoint = "https://management.azure.com/#a"`},
	} {
		steps = append(steps, resource.TestStep{Config: azureServicePrincipalHCL(name, refused[1:]...), PlanOnly: true, ExpectError: regexp.MustCompile(refused[0])})
	}
	// Values that are only known during the apply are checked again.
	for _, refused := range [][]string{
		{"must not be blank", "", azureServicePrincipalPassword, `environments = [terraform_data.test.output]`},
		{`password looks like a\s+date`, "2024-01-01T00:00:00Z", `password = terraform_data.test.output`},
	} {
		steps = append(steps, resource.TestStep{
			Config:      azureServicePrincipalHCL(name, refused[2:]...) + fmt.Sprintf("resource \"terraform_data\" \"test\" {\n  input = %q\n}\n", refused[1]),
			ExpectError: regexp.MustCompile(refused[0]),
		})
	}
	azureServicePrincipalTest(t, append(steps, resource.TestStep{Config: azureServicePrincipalHCL(name, azureServicePrincipalPassword)})...)
}

// These never reached an empty plan.
func TestAccAzureServicePrincipalAcceptsOtherSpellings(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := azureServicePrincipalHCL(name, azureServicePrincipalPassword, `description = " padded "`, fmt.Sprintf("space_id = %q", strings.ToLower(octoClient.GetSpaceID())),
		`environments = [octopusdeploy_environment.test.id, lower(octopusdeploy_environment.test.id)]`)
	azureServicePrincipalTest(t, resource.TestStep{Config: strings.Replace(config, "3e2b1c9a", "3E2B1C9A", 1)})
}

// An imported account with ignore_changes for the password could not be updated. Keeping the
// password must not send it to another server.
func TestAccAzureServicePrincipalKeepsAnUnknownPassword(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	ignored := azureServicePrincipalPassword + "\n  lifecycle {\n    ignore_changes = [password]\n  }"
	forgotten := strings.Replace(azureServicePrincipalHCL(name, ignored), `resource "octopusdeploy_azure_service_principal" "test"`, `resource "octopusdeploy_azure_service_principal" "other"`, 1)
	azureServicePrincipalTest(t,
		resource.TestStep{Config: azureServicePrincipalHCL(name, azureServicePrincipalPassword), Check: saveAzureServicePrincipalID(&id)},
		// The state forgets the account, and imports it again without its password.
		resource.TestStep{
			Config: strings.Split(forgotten, `resource "octopusdeploy_azure_service_principal"`)[0] + "removed {\n  from = octopusdeploy_azure_service_principal.test\n  lifecycle {\n    destroy = false\n  }\n}\n",
		},
		resource.TestStep{
			ResourceName:       azureServicePrincipalResourceName,
			Config:             azureServicePrincipalHCL(name, ignored),
			ImportState:        true,
			ImportStateIdFunc:  func(*terraform.State) (string, error) { return id, nil },
			ImportStatePersist: true,
		},
		resource.TestStep{
			Config:           azureServicePrincipalHCL(name, ignored, `description = "one"`),
			ConfigPlanChecks: azureServicePrincipalAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckNoResourceAttr(azureServicePrincipalResourceName, "password"),
		},
		resource.TestStep{
			Config:      azureServicePrincipalHCL(name, ignored, `authentication_endpoint = "https://login.example.com/"`),
			ExpectError: regexp.MustCompile(`not\s+sent\s+to\s+another\s+server`),
		},
		resource.TestStep{
			Config: azureServicePrincipalHCL(name, ignored, `authentication_endpoint = "https://login.microsoftonline.com/"`),
		},
	)
}

// The replacement in another space was created without the limits that only Octopus held, and
// an account in another space could not be imported.
func TestAccAzureServicePrincipalInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	moved := fmt.Sprintf("space_id = %q", space.ID)
	azureServicePrincipalTest(t,
		resource.TestStep{Config: azureServicePrincipalHCL(name, azureServicePrincipalPassword), Check: saveAzureServicePrincipalID(&id)},
		resource.TestStep{
			PreConfig:   func() { limitAwsOIDCAccount(t, name, id) },
			Config:      azureServicePrincipalHCL(name, azureServicePrincipalPassword, moved),
			ExpectError: regexp.MustCompile("would\\s+lose"),
		},
		resource.TestStep{
			Config:           azureServicePrincipalHCL(name, azureServicePrincipalPassword, moved, `environments = []`, `tenants = []`, `tenant_tags = []`),
			ConfigPlanChecks: azureServicePrincipalAction(plancheck.ResourceActionReplace),
			Check:            resource.ComposeTestCheckFunc(saveAzureServicePrincipalID(&id), resource.TestCheckResourceAttr(azureServicePrincipalResourceName, "space_id", space.ID)),
		},
		resource.TestStep{
			ResourceName:      azureServicePrincipalResourceName,
			ImportState:       true,
			ImportStateIdFunc: func(*terraform.State) (string, error) { return space.ID + ":" + id, nil },
			ImportStateVerify: true,
			// Octopus never returns the password
			ImportStateVerifyIgnore: []string{"password"},
		},
	)
}
