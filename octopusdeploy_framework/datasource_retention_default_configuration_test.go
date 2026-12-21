package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The data source reports the one retention default configuration the instance
// holds, however it came by it, so what it reports of a configuration this
// resource wrote is what the instance now holds for it.
func TestAccRetentionDefaultConfigurationDataSource(t *testing.T) {
	dataSourceName := "data.octopusdeploy_retention_default_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckRetentionDefaultConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotRetentionDefaultConfiguration,
				Config:    testAccRetentionDefaultConfigurationConfig(3650) + testAccRetentionDefaultConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(3650),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.RetentionDefaultConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "retention_days", "3650"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the configuration of the instance as
// it stands, default or no default, which is what an instance no configuration of
// this type has ever been written for answers with.
func TestAccRetentionDefaultConfigurationDataSourceAlone(t *testing.T) {
	dataSourceName := "data.octopusdeploy_retention_default_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckRetentionDefaultConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotRetentionDefaultConfiguration,
				Config:    testAccRetentionDefaultConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.RetentionDefaultConfigurationID),
					testAccCheckRetentionDefaultConfigurationDataSourceMatchesTheInstance(dataSourceName),
				),
			},
		},
	})
}

func testAccRetentionDefaultConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_retention_default_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to
// read it afterwards, because Terraform reads a data source it is not told
// otherwise to wait for before anything is written to the instance.
func testAccRetentionDefaultConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_retention_default_configuration" "acceptance" {
  depends_on = [octopusdeploy_retention_default_configuration.acceptance]
}
`
}

// testAccCheckRetentionDefaultConfigurationDataSourceMatchesTheInstance asks the
// data source whether it reports the default the instance holds, including the
// absence of one, which a data source of a singleton has to be able to report
// because an instance is installed holding none.
func testAccCheckRetentionDefaultConfigurationDataSourceMatchesTheInstance(dataSourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		configuration, err := getRetentionDefaultConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving retention default configuration: %s", err)
		}

		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("not found: %s", dataSourceName)
		}

		reported, isReported := rs.Primary.Attributes["retention_days"]

		if configuration.RetentionDays == nil {
			if isReported {
				return fmt.Errorf("the data source should report no default, but reports %s days", reported)
			}

			return nil
		}

		if !isReported {
			return fmt.Errorf("the data source should report %d days, but reports no default", *configuration.RetentionDays)
		}

		if reported != fmt.Sprintf("%d", *configuration.RetentionDays) {
			return fmt.Errorf("the data source should report %d days, but reports %s", *configuration.RetentionDays, reported)
		}

		return nil
	}
}
