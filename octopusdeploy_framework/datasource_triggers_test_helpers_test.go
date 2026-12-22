package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// testAccCheckDataSourceIDSet asserts the data source read completed, which is
// what distinguishes "no results" from "never read".
func testAccCheckDataSourceIDSet(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set for %s", name)
		}

		return nil
	}
}

// testAccTriggerResourceID builds the identifier used throughout a trigger data
// source test. It is letters only because these identifiers are also used as
// Terraform resource names, and a name may not begin with a digit.
func testAccTriggerResourceID() string {
	return acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
}

// testAccTriggerProjectFixtures creates the project a trigger data source test
// attaches its triggers to. Every trigger kind is scoped to a project, so all
// six data source tests start from this.
func testAccTriggerProjectFixtures(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_lifecycles" "default" {
  ids          = null
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_project" "%[1]s" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}
`, resourceID)
}

// The three helpers below read one attribute out of an object produced by a
// flatten function. They name the attribute in the failure so a broken mapping
// points at the attribute that changed rather than at the whole object.

func requireTriggerString(t *testing.T, attributes map[string]attr.Value, name string, expected string) {
	t.Helper()

	value, ok := attributes[name].(types.String)
	require.Truef(t, ok, "%s is a %T, not a string", name, attributes[name])
	require.Equal(t, expected, value.ValueString())
}

func requireTriggerBool(t *testing.T, attributes map[string]attr.Value, name string, expected bool) {
	t.Helper()

	value, ok := attributes[name].(types.Bool)
	require.Truef(t, ok, "%s is a %T, not a bool", name, attributes[name])
	require.Equal(t, expected, value.ValueBool())
}

func requireTriggerStrings(t *testing.T, attributes map[string]attr.Value, name string, expected []string) {
	t.Helper()

	list, ok := attributes[name].(types.List)
	require.Truef(t, ok, "%s is a %T, not a list", name, attributes[name])

	values := make([]string, 0, len(list.Elements()))
	for _, element := range list.Elements() {
		value, ok := element.(types.String)
		require.Truef(t, ok, "%s holds a %T, not a string", name, element)
		values = append(values, value.ValueString())
	}

	require.Equal(t, expected, values)
}

func requireTriggerEmptyList(t *testing.T, attributes map[string]attr.Value, name string) {
	t.Helper()

	list, ok := attributes[name].(types.List)
	require.Truef(t, ok, "%s is a %T, not a list", name, attributes[name])
	require.False(t, list.IsNull(), "%s is null rather than empty", name)
	require.Empty(t, list.Elements())
}

// requireTriggerObject reports the nested object of a flattened trigger, so a
// test can assert one action or schedule of a scheduled trigger while the others
// stay null.
func requireTriggerObject(t *testing.T, attributes map[string]attr.Value, name string) map[string]attr.Value {
	t.Helper()

	object, ok := attributes[name].(types.Object)
	require.Truef(t, ok, "%s is a %T, not an object", name, attributes[name])
	require.False(t, object.IsNull(), "%s is null", name)

	return object.Attributes()
}

func requireTriggerObjectNull(t *testing.T, attributes map[string]attr.Value, name string) {
	t.Helper()

	object, ok := attributes[name].(types.Object)
	require.Truef(t, ok, "%s is a %T, not an object", name, attributes[name])
	require.True(t, object.IsNull(), "%s is not null", name)
}
