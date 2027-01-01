package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The data source reports the one server configuration the instance holds,
// however it came by it, so what it reports of a configuration this resource
// wrote is what the instance now holds for it.
func TestAccServerConfigurationDataSource(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	dataSourceName := "data.octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("https://octopus.example.com") + testAccServerConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.ServerConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "server_uri", "https://octopus.example.com"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the configuration of the instance as
// it stands, URI or no URI, which is what an instance no configuration of this
// type has ever been written for answers with.
func TestAccServerConfigurationDataSourceAlone(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	dataSourceName := "data.octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.ServerConfigurationID),
					testAccCheckServerConfigurationDataSourceMatchesTheInstance(dataSourceName),
				),
			},
		},
	})
}

func testAccServerConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_server_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to
// read it afterwards, because Terraform reads a data source it is not told
// otherwise to wait for before anything is written to the instance.
func testAccServerConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_server_configuration" "acceptance" {
  depends_on = [octopusdeploy_server_configuration.acceptance]
}
`
}

// testAccCheckServerConfigurationDataSourceMatchesTheInstance asks the data source
// whether it reports the URI the instance holds, including the absence of one,
// which a data source of a singleton has to be able to report because an instance
// is installed holding none.
func testAccCheckServerConfigurationDataSourceMatchesTheInstance(dataSourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		configuration, err := getServerConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving server configuration: %s", err)
		}

		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("not found: %s", dataSourceName)
		}

		reported := rs.Primary.Attributes["server_uri"]

		if reported != configuration.ServerUri {
			return fmt.Errorf("the data source should report %q, but reports %q", configuration.ServerUri, reported)
		}

		return nil
	}
}
