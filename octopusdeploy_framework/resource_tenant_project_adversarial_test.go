package octopusdeploy_framework

import (
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Blank environment IDs only failed at apply, with Octopus's
// "referenced environments do not exist" error. They are refused at plan
// now, before any tenant is loaded.
func TestAccTenantProjectAdversarialValidatesPlan(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccTenantProjectAdvConfig(`environment_ids = [""]`),
				ExpectError: regexp.MustCompile(`must not contain blank entries`),
			},
			{
				Config:      testAccTenantProjectAdvConfig(`environment_ids = ["Environments-1", " "]`),
				ExpectError: regexp.MustCompile(`must not contain blank entries`),
			},
		},
	})
}

func testAccTenantProjectAdvConfig(env string) string {
	return `resource "octopusdeploy_tenant_project" "adv" {
	tenant_id       = "Tenants-1"
	project_id      = "Projects-1"
	` + env + `
}`
}

// Changing the space of a tenant project connection in place would load
// the tenant from the new space and overwrite whatever is there; the
// space must replace the resource, as tenant_id and project_id do.
func TestTenantProjectSpaceIDRequiresReplace(t *testing.T) {
	s := schemas.TenantProjectsSchema{}.GetResourceSchema()
	sa, ok := s.Attributes["space_id"].(resourceSchema.StringAttribute)
	if !ok {
		t.Fatalf("space_id is %T, expected StringAttribute", s.Attributes["space_id"])
	}
	if len(sa.PlanModifiers) < 2 {
		t.Errorf("space_id has %d plan modifiers, expected UseStateForUnknown and RequiresReplace", len(sa.PlanModifiers))
	}
}
