package octopusdeploy_framework

import (
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Plan-time refusals. Octopus treats an empty posted value as a deletion
// (DeletionAnalysis in TenantCommonVariableSynchronizer), so a missing or
// empty value must never reach the apply; a second scope block is silently
// ignored (only scope[0] is sent), and a blank scope member is an
// environment Octopus has not connected to the tenant.
func TestAccTenantCommonVariableAdversarialValidatesPlan(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccTenantCommonVariableAdvConfig("v1", "", ""),
				ExpectError: regexp.MustCompile(`'value' must be set`),
			},
			{
				Config:      testAccTenantCommonVariableAdvConfig("v2", "", `value = ""`),
				ExpectError: regexp.MustCompile(`'value' must be set`),
			},
			{
				Config: testAccTenantCommonVariableAdvConfig("v3", "x", `scope { environment_ids = ["Environments-1"] }
	scope { environment_ids = ["Environments-2"] }`),
				ExpectError: regexp.MustCompile(`Only one 'scope' block`),
			},
			{
				Config:      testAccTenantCommonVariableAdvConfig("v4", "x", `scope { environment_ids = [""] }`),
				ExpectError: regexp.MustCompile(`must not contain blank entries`),
			},
		},
	})
}

func testAccTenantCommonVariableAdvConfig(name, value, extra string) string {
	v := ""
	if value != "" {
		v = "\n\tvalue = \"" + value + "\""
	}
	if extra != "" {
		v += "\n\t" + extra
	}
	return `resource "octopusdeploy_tenant_common_variable" "` + name + `" {
	tenant_id               = "Tenants-1"
	library_variable_set_id = "LibraryVariableSets-1"
	template_id             = "template-1"` + v + `
}`
}

// Changing the identity of a tenant common variable must replace it: an
// in-place change posts the existing ID with a new owner/template, which
// Octopus refuses as conflicting properties.
func TestTenantCommonVariableIdentityRequiresReplace(t *testing.T) {
	s := schemas.GetTenantCommonVariableResourceSchema()
	for _, attr := range []string{"tenant_id", "library_variable_set_id", "template_id", "space_id"} {
		a, ok := s.Attributes[attr]
		if !ok {
			t.Fatalf("attribute %s missing from schema", attr)
		}
		sa, ok := a.(resourceSchema.StringAttribute)
		if !ok {
			t.Fatalf("attribute %s is %T, expected StringAttribute", attr, a)
		}
		if len(sa.PlanModifiers) == 0 {
			t.Errorf("attribute %s has no plan modifiers; expected RequiresReplace", attr)
		}
	}
}
