package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The data source reports the one upgrade configuration the instance holds,
// which is the policy it was installed with however it came by it, so what it
// reports of a configuration this resource wrote is what the instance now holds
// for it.
func TestAccUpgradeConfigurationDataSource(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	dataSourceName := "data.octopusdeploy_upgrade_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationConfig("NeverShow", false, false) + testAccUpgradeConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationSettings("NeverShow", false, false),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.UpgradeConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "notification_mode", "NeverShow"),
					resource.TestCheckResourceAttr(dataSourceName, "allow_checking", "false"),
					resource.TestCheckResourceAttr(dataSourceName, "include_statistics", "false"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the configuration of the instance as
// it stands, which is what an instance no configuration of this type has ever
// been written for holds.
func TestAccUpgradeConfigurationDataSourceAlone(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	dataSourceName := "data.octopusdeploy_upgrade_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.UpgradeConfigurationID),
					resource.TestCheckResourceAttrWith(dataSourceName, "notification_mode", func(value string) error {
						if value != upgradeConfigurationHeld.NotificationMode {
							return fmt.Errorf("the data source should report the notification mode the instance holds, %q, but reports %q", upgradeConfigurationHeld.NotificationMode, value)
						}

						return nil
					}),
					resource.TestCheckResourceAttrWith(dataSourceName, "allow_checking", func(value string) error {
						if value != fmt.Sprintf("%t", upgradeConfigurationHeld.AllowChecking) {
							return fmt.Errorf("the data source should report the allow_checking the instance holds, %q, but reports %q", fmt.Sprintf("%t", upgradeConfigurationHeld.AllowChecking), value)
						}

						return nil
					}),
					resource.TestCheckResourceAttrWith(dataSourceName, "include_statistics", func(value string) error {
						if value != fmt.Sprintf("%t", upgradeConfigurationHeld.IncludeStatistics) {
							return fmt.Errorf("the data source should report the include_statistics the instance holds, %q, but reports %q", fmt.Sprintf("%t", upgradeConfigurationHeld.IncludeStatistics), value)
						}

						return nil
					}),
				),
			},
		},
	})
}

func testAccUpgradeConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_upgrade_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to
// read it afterwards, because Terraform reads a data source it is not told
// otherwise to wait for before anything is written to the instance.
func testAccUpgradeConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_upgrade_configuration" "acceptance" {
  depends_on = [octopusdeploy_upgrade_configuration.acceptance]
}
`
}
