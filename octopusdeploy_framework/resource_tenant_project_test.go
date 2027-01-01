package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// TestAccTenantProjectEnvironmentOrderIsNotSignificant covers what the list shape
// could not express: Octopus keeps the environments of a tenant project in a
// collection of its own, so writing the same environments the other way round
// must not be a change, and a state that Octopus answers in a different order
// must not be an update.
func TestAccTenantProjectEnvironmentOrderIsNotSignificant(t *testing.T) {
	t.Parallel()
	// Letters only: this ID also names the resources in the config, and a Terraform
	// resource name may not begin with a digit.
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_tenant_project." + resourceID
	firstEnvironment := "octopusdeploy_environment." + resourceID + "_first"
	secondEnvironment := "octopusdeploy_environment." + resourceID + "_second"

	checkBothEnvironments := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(prefix, "environment_ids.#", "2"),
		resource.TestCheckTypeSetElemAttrPair(prefix, "environment_ids.*", firstEnvironment, "id"),
		resource.TestCheckTypeSetElemAttrPair(prefix, "environment_ids.*", secondEnvironment, "id"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccTenantProjectEnvironmentOrderConfig(resourceID, "second", "first"),
				Check:  checkBothEnvironments,
			},
			{
				// The same two environments, written the other way round.
				Config: testAccTenantProjectEnvironmentOrderConfig(resourceID, "first", "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop),
					},
				},
				Check: checkBothEnvironments,
			},
			{
				// Dropping one of them is a real change.
				Config: testAccTenantProjectSingleEnvironmentConfig(resourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "environment_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(prefix, "environment_ids.*", firstEnvironment, "id"),
				),
			},
			{
				// Nothing is left to settle.
				Config: testAccTenantProjectSingleEnvironmentConfig(resourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "environment_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(prefix, "environment_ids.*", firstEnvironment, "id"),
				),
			},
			{
				// An import reads the tenant and project back from the composite ID.
				// Both are required attributes, so leaving them unset replaces the resource.
				ResourceName:      prefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccTenantProjectEnvironmentOrderConfig(resourceID string, first string, second string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s_first" {
  name = "%[1]s first"
}

resource "octopusdeploy_environment" "%[1]s_second" {
  name = "%[1]s second"
}

resource "octopusdeploy_project" "%[1]s" {
  name             = "%[1]s project"
  lifecycle_id     = "Lifecycles-1"
  project_group_id = "ProjectGroups-1"
}

resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s tenant"
}

resource "octopusdeploy_tenant_project" "%[1]s" {
  tenant_id       = octopusdeploy_tenant.%[1]s.id
  project_id      = octopusdeploy_project.%[1]s.id
  environment_ids = [octopusdeploy_environment.%[1]s_%[2]s.id, octopusdeploy_environment.%[1]s_%[3]s.id]
}
`, resourceID, first, second)
}

func testAccTenantProjectSingleEnvironmentConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s_first" {
  name = "%[1]s first"
}

resource "octopusdeploy_environment" "%[1]s_second" {
  name = "%[1]s second"
}

resource "octopusdeploy_project" "%[1]s" {
  name             = "%[1]s project"
  lifecycle_id     = "Lifecycles-1"
  project_group_id = "ProjectGroups-1"
}

resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s tenant"
}

resource "octopusdeploy_tenant_project" "%[1]s" {
  tenant_id       = octopusdeploy_tenant.%[1]s.id
  project_id      = octopusdeploy_project.%[1]s.id
  environment_ids = [octopusdeploy_environment.%[1]s_first.id]
}
`, resourceID)
}
