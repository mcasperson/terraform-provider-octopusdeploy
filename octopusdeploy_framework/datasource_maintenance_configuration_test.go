package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The data source reports the one maintenance configuration the instance holds,
// however it came by it, so what it reports of a configuration this resource
// wrote is the mode the instance is now in.
func TestAccMaintenanceConfigurationDataSource(t *testing.T) {
	dataSourceName := "data.octopusdeploy_maintenance_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotMaintenanceConfiguration,
				Config:    testAccMaintenanceConfigurationConfig(true) + testAccMaintenanceConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMaintenanceConfigurationMode(true),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.MaintenanceConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "is_in_maintenance_mode", "true"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the mode the instance is in, which is
// the mode an instance is installed holding until something writes another one:
// not in maintenance mode.
func TestAccMaintenanceConfigurationDataSourceAlone(t *testing.T) {
	dataSourceName := "data.octopusdeploy_maintenance_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotMaintenanceConfiguration,
				Config:    testAccMaintenanceConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.MaintenanceConfigurationID),
					testAccCheckMaintenanceConfigurationDataSourceMatchesTheInstance(dataSourceName),
				),
			},
		},
	})
}

func testAccMaintenanceConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_maintenance_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to read
// it afterwards, because Terraform reads a data source it is not told otherwise to
// wait for before anything is written to the instance.
func testAccMaintenanceConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_maintenance_configuration" "acceptance" {
  depends_on = [octopusdeploy_maintenance_configuration.acceptance]
}
`
}

// testAccCheckMaintenanceConfigurationLeftAlone asks the instance at the end of a
// test whether it still holds the mode it held before the test began, which is
// what a test that wrote nothing to the instance leaves behind.
func testAccCheckMaintenanceConfigurationLeftAlone(_ *terraform.State) error {
	if maintenanceConfigurationHeld == nil {
		return fmt.Errorf("the maintenance configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getMaintenanceConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving maintenance configuration: %s", err)
	}

	if configuration.IsInMaintenanceMode != maintenanceConfigurationHeld.IsInMaintenanceMode {
		return fmt.Errorf("the maintenance configuration should have been left alone: it should hold maintenance mode %t but holds %t",
			maintenanceConfigurationHeld.IsInMaintenanceMode, configuration.IsInMaintenanceMode)
	}

	return nil
}

// testAccCheckMaintenanceConfigurationDataSourceMatchesTheInstance asks the data
// source whether it reports the maintenance mode the instance holds, which a data
// source of a singleton has to be able to report because an instance is installed
// holding one whether or not anything has ever written to it.
func testAccCheckMaintenanceConfigurationDataSourceMatchesTheInstance(dataSourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		configuration, err := getMaintenanceConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving maintenance configuration: %s", err)
		}

		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("not found: %s", dataSourceName)
		}

		if mode := rs.Primary.Attributes["is_in_maintenance_mode"]; mode != fmt.Sprintf("%t", configuration.IsInMaintenanceMode) {
			return fmt.Errorf("the data source should report maintenance mode %t, but reports %s", configuration.IsInMaintenanceMode, mode)
		}

		return nil
	}
}
