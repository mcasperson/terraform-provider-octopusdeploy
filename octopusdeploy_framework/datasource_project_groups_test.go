package octopusdeploy_framework

import (
	"fmt"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceProjectGroups(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := fmt.Sprintf("data.octopusdeploy_project_groups.%s", localName)
	groupResourceName := fmt.Sprintf("octopusdeploy_project_group.%s", localName)
	groupName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	take := 10

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testProjectGroupCheckDestroy,
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccCheckProjectGroupsDataSourceID(prefix),
				),
				Config: testAccDataSourceProjectGroupsEmpty(localName),
			},
			{
				Check: resource.ComposeTestCheckFunc(
					testAccCheckProjectGroupsDataSourceID(prefix),
					resource.TestCheckResourceAttr(prefix, "project_groups.#", "1"),
					resource.TestCheckResourceAttrPair(prefix, "project_groups.0.id", groupResourceName, "id"),
				),
				Config: testAccProjectGroupConfig(localName, groupName) + testAccDataSourceProjectGroupsConfig(localName, take),
			},
		},
	})
}

func testAccCheckProjectGroupsDataSourceID(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		all := s.RootModule().Resources
		rs, ok := all[n]
		if !ok {
			return fmt.Errorf("cannot find ProjectGroups data source: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("snapshot ProjectGroups source ID not set")
		}
		return nil
	}
}

func testAccProjectGroupConfig(localName string, name string) string {
	return fmt.Sprintf(`resource "octopusdeploy_project_group" "%s" {
		name = "%s"
	}
`, localName, name)
}

func testAccDataSourceProjectGroupsConfig(localName string, take int) string {
	return fmt.Sprintf(`data "octopusdeploy_project_groups" "%s" {
		ids        = [octopusdeploy_project_group.%s.id]
		depends_on = [octopusdeploy_project_group.%s]
		take       = %v
	}`, localName, localName, localName, take)
}

func testAccDataSourceProjectGroupsEmpty(localName string) string {
	return fmt.Sprintf(`data "octopusdeploy_project_groups" "%s" {}`, localName)
}
