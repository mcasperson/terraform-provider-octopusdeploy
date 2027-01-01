package octopusdeploy_framework

import (
	"fmt"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"strings"
	"testing"
)

func TestAccDataSourceUsers(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := fmt.Sprintf("data.octopusdeploy_users.%s", localName)
	username := "d"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUsersDataSourceID(name),
					resource.TestCheckResourceAttrSet(name, "users.#"),
				),
				Config: testAccDataSourceUsersConfig(localName, username),
			},
		},
	})
}

func testAccCheckUsersDataSourceID(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		all := s.RootModule().Resources
		rs, ok := all[n]
		if !ok {
			return fmt.Errorf("cannot find Users data source: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("snapshot Users source ID not set")
		}
		return nil
	}
}

func testAccDataSourceUsersConfig(localName string, username string) string {
	return fmt.Sprintf(`data "octopusdeploy_users" "%s" {
		filter = "%s"
	}`, localName, username)
}

// The users collection ignores the ids query, so the data source must narrow the result to the requested ids.
func TestAccDataSourceUsersFilteredByIds(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := fmt.Sprintf("data.octopusdeploy_users.%s", localName)
	resourceName := fmt.Sprintf("octopusdeploy_user.%s", localName)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "users.#", "1"),
					resource.TestCheckResourceAttrPair(name, "users.0.id", resourceName, "id"),
				),
				Config: testAccDataSourceUsersByIdsConfig(localName),
			},
		},
	})
}

func testAccDataSourceUsersByIdsConfig(localName string) string {
	return fmt.Sprintf(`resource "octopusdeploy_user" "%s" {
		display_name  = "Users data source by ID"
		email_address = "users.data.source.by.id@example.org"
		is_active     = true
		is_service    = false
		password      = "Password01!"
		username      = "users-ds-%s"
	}

	data "octopusdeploy_users" "%s" {
		ids = [octopusdeploy_user.%s.id]
	}`, localName, strings.ToLower(localName), localName, localName)
}
