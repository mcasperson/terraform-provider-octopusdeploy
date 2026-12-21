package octopusdeploy_framework

import (
	"fmt"
	"testing"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The data source reports the one telemetry configuration the instance holds,
// which is the reporting it was installed to do however it came by it, so what it
// reports of a configuration this resource wrote is what the instance now holds
// for it.
func TestAccTelemetryConfigurationDataSource(t *testing.T) {
	dataSourceName := "data.octopusdeploy_telemetry_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationConfig(false, "UsageOnly") + testAccTelemetryConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationSettings(false, "UsageOnly"),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.TelemetryConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(dataSourceName, "mode", "UsageOnly"),
					resource.TestCheckResourceAttr(dataSourceName, "is_telemetry_enforced", "false"),
					resource.TestCheckResourceAttrSet(dataSourceName, "show_as_new_until"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the configuration of the instance as
// it stands, which is what an instance no configuration of this type has ever
// been written for holds.
func TestAccTelemetryConfigurationDataSourceAlone(t *testing.T) {
	dataSourceName := "data.octopusdeploy_telemetry_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.TelemetryConfigurationID),
					resource.TestCheckResourceAttrWith(dataSourceName, "mode", func(value string) error {
						if value != telemetryConfigurationHeld.Mode {
							return fmt.Errorf("the data source should report the mode the instance holds, %q, but reports %q", telemetryConfigurationHeld.Mode, value)
						}

						return nil
					}),
					resource.TestCheckResourceAttrWith(dataSourceName, "enabled", func(value string) error {
						if value != fmt.Sprintf("%t", telemetryConfigurationHeld.Enabled) {
							return fmt.Errorf("the data source should report the enabled the instance holds, %q, but reports %q", fmt.Sprintf("%t", telemetryConfigurationHeld.Enabled), value)
						}

						return nil
					}),
					// What the instance reports of its own accord is reported too:
					// the enforcement comes from its licence and the date the
					// configuration stopped being presented as new is its own.
					resource.TestCheckResourceAttrWith(dataSourceName, "is_telemetry_enforced", func(value string) error {
						if value != fmt.Sprintf("%t", telemetryConfigurationHeld.IsTelemetryEnforced) {
							return fmt.Errorf("the data source should report the enforcement the instance holds, %q, but reports %q", fmt.Sprintf("%t", telemetryConfigurationHeld.IsTelemetryEnforced), value)
						}

						return nil
					}),
					resource.TestCheckResourceAttrWith(dataSourceName, "show_as_new_until", func(value string) error {
						expected := telemetryConfigurationHeld.ShowAsNewUntil.Format(time.RFC3339)
						if value != expected {
							return fmt.Errorf("the data source should report the date the instance stopped presenting the configuration as new, %q, but reports %q", expected, value)
						}

						return nil
					}),
				),
			},
		},
	})
}

func testAccTelemetryConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_telemetry_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to
// read it afterwards, because Terraform reads a data source it is not told
// otherwise to wait for before anything is written to the instance.
func testAccTelemetryConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_telemetry_configuration" "acceptance" {
  depends_on = [octopusdeploy_telemetry_configuration.acceptance]
}
`
}
