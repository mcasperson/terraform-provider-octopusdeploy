package octopusdeploy_framework

import (
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Plan-time refusals. Octopus treats an empty posted value as a deletion
// (DeletionAnalysis in the decompiled server), so a missing or empty value
// must never reach the apply; a second scope block is silently ignored by
// the provider (only scope[0] is sent), and a blank scope member is an
// environment Octopus has not connected to the tenant and project.
func TestAccTenantProjectVariableAdversarialValidatesPlan(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccTenantProjectVariableAdvConfig("v1", "", `environment_id = "Environments-1"`),
				ExpectError: regexp.MustCompile(`'value' must be set`),
			},
			{
				Config:      testAccTenantProjectVariableAdvConfig("v2", "", `scope { environment_ids = ["Environments-1"] }`),
				ExpectError: regexp.MustCompile(`'value' must be set`),
			},
			{
				Config:      testAccTenantProjectVariableAdvConfig("v3", "x", "scope { environment_ids = [\"Environments-1\"] }\n\tscope { environment_ids = [\"Environments-2\"] }"),
				ExpectError: regexp.MustCompile(`Only one 'scope' block`),
			},
			{
				Config:      testAccTenantProjectVariableAdvConfig("v4", "x", `scope { environment_ids = [""] }`),
				ExpectError: regexp.MustCompile(`must not contain blank entries`),
			},
			{
				Config:      testAccTenantProjectVariableAdvConfig("v5", "x", "environment_id = \"Environments-1\"\n\tscope { environment_ids = [\"Environments-1\"] }"),
				ExpectError: regexp.MustCompile(`Cannot specify both`),
			},
		},
	})
}

func testAccTenantProjectVariableAdvConfig(name, value, scope string) string {
	valueAttr := ""
	if value != "" {
		valueAttr = "\n\tvalue = \"" + value + "\""
	}
	return `resource "octopusdeploy_tenant_project_variable" "` + name + `" {
	tenant_id   = "Tenants-1"
	project_id  = "Projects-1"
	template_id = "template-1"` + valueAttr + `
	` + scope + `
}`
}

// Changing the identity of a tenant project variable (tenant, project,
// template or space) must replace it: the V2 update posts the variable's
// existing ID with the new owner/template, which Octopus refuses as
// conflicting properties, and a tenant change looks the ID up in the
// wrong tenant. The schema must therefore carry RequiresReplace on each.
func TestTenantProjectVariableIdentityRequiresReplace(t *testing.T) {
	s := schemas.TenantProjectVariableSchema{}.GetResourceSchema()
	for _, attr := range []string{"tenant_id", "project_id", "template_id", "space_id"} {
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
