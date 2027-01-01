package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The data source reports the configuration of the space it names, which is the
// one the resource of the same test wrote.
func TestAccDataSourceDashboardConfiguration(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_dashboard_configuration." + resourceID
	dataSourceName := "data.octopusdeploy_dashboard_configuration." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDashboardConfigurationFilteredConfig(resourceID, space.ID, 7, true) +
					testAccDataSourceDashboardConfigurationWithResourceConfig(resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", space.ID),
					resource.TestCheckResourceAttrPair(dataSourceName, "space_id", resourceName, "space_id"),
					resource.TestCheckResourceAttrPair(dataSourceName, "project_limit", resourceName, "project_limit"),
					resource.TestCheckResourceAttrPair(dataSourceName, "hide_inactive_projects", resourceName, "hide_inactive_projects"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_environment_ids.0", resourceName, "included_environment_ids.0"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_environment_tags.0", resourceName, "included_environment_tags.0"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_project_group_ids.0", resourceName, "included_project_group_ids.0"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_project_ids.0", resourceName, "included_project_ids.0"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_project_tags.0", resourceName, "included_project_tags.0"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_tenant_ids.0", resourceName, "included_tenant_ids.0"),
					resource.TestCheckResourceAttrPair(dataSourceName, "included_tenant_tags.0", resourceName, "included_tenant_tags.0"),
				),
			},
		},
	})
}

// A space that has never been filtered has no configuration of its own, so the
// data source reports the defaults Octopus applies to it rather than failing.
func TestAccDataSourceDashboardConfigurationWithoutConfiguration(t *testing.T) {
	t.Parallel()
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	dataSourceName := "data.octopusdeploy_dashboard_configuration." + resourceID
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceDashboardConfigurationConfig(resourceID, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", space.ID),
					resource.TestCheckResourceAttr(dataSourceName, "space_id", space.ID),
					resource.TestCheckResourceAttr(dataSourceName, "hide_inactive_projects", "false"),
					resource.TestCheckNoResourceAttr(dataSourceName, "project_limit"),
					resource.TestCheckResourceAttr(dataSourceName, "included_environment_ids.#", "0"),
					resource.TestCheckResourceAttr(dataSourceName, "included_environment_tags.#", "0"),
					resource.TestCheckResourceAttr(dataSourceName, "included_project_group_ids.#", "0"),
					resource.TestCheckResourceAttr(dataSourceName, "included_project_ids.#", "0"),
					resource.TestCheckResourceAttr(dataSourceName, "included_project_tags.#", "0"),
					resource.TestCheckResourceAttr(dataSourceName, "included_tenant_ids.#", "0"),
					resource.TestCheckResourceAttr(dataSourceName, "included_tenant_tags.#", "0"),
				),
			},
		},
	})
}

func testAccDataSourceDashboardConfigurationConfig(resourceID, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`
data "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id = "%[2]s"
}
`, resourceID, spaceID)
}

// The data source of a test that also writes a configuration has to wait for it,
// because nothing else orders the two reads. The configuration of the space is
// already pinned to a provider by the resource's own configuration, which is why
// this block names none.
func testAccDataSourceDashboardConfigurationWithResourceConfig(resourceID, spaceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_dashboard_configuration" "%[1]s" {
  space_id = "%[2]s"

  depends_on = [octopusdeploy_dashboard_configuration.%[1]s]
}
`, resourceID, spaceID)
}
