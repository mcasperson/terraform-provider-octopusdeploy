package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The data source reports the one trace file export configuration the instance
// holds, however it came by it, so what it reports of a configuration this
// resource wrote is what the instance now holds for it.
func TestAccOpenTelemetryTraceFileExportConfigurationDataSource(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	dataSourceName := "data.octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationConfig(true, 640, 3) + testAccOpenTelemetryTraceFileExportConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(true, 640, 3),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.OpenTelemetryTraceFileExportConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "max_storage_size_megabytes", "640"),
					resource.TestCheckResourceAttr(dataSourceName, "retention_days", "3"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the configuration of the instance as
// it stands, export switched on or off, which is what an instance no configuration
// of this type has ever been written for answers with: the export Octopus installs
// writes no trace files anywhere.
func TestAccOpenTelemetryTraceFileExportConfigurationDataSourceAlone(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	dataSourceName := "data.octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.OpenTelemetryTraceFileExportConfigurationID),
					testAccCheckOpenTelemetryTraceFileExportConfigurationDataSourceMatchesTheInstance(dataSourceName),
				),
			},
		},
	})
}

func testAccOpenTelemetryTraceFileExportConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_open_telemetry_trace_file_export_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to
// read it afterwards, because Terraform reads a data source it is not told
// otherwise to wait for before anything is written to the instance.
func testAccOpenTelemetryTraceFileExportConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_open_telemetry_trace_file_export_configuration" "acceptance" {
  depends_on = [octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance]
}
`
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationDataSourceMatchesTheInstance
// asks the data source whether it reports the export, the storage budget and the
// age the instance holds, which a data source of a singleton has to be able to
// report because an instance is installed holding the ones Octopus installs it
// with.
func testAccCheckOpenTelemetryTraceFileExportConfigurationDataSourceMatchesTheInstance(dataSourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
		}

		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("not found: %s", dataSourceName)
		}

		if enabled := rs.Primary.Attributes["enabled"]; enabled != fmt.Sprintf("%t", configuration.Enabled) {
			return fmt.Errorf("the data source should report enabled %t, but reports %s", configuration.Enabled, enabled)
		}

		if megabytes := rs.Primary.Attributes["max_storage_size_megabytes"]; megabytes != fmt.Sprintf("%d", configuration.MaxStorageSizeMegabytes) {
			return fmt.Errorf("the data source should report %d megabytes, but reports %s", configuration.MaxStorageSizeMegabytes, megabytes)
		}

		if days := rs.Primary.Attributes["retention_days"]; days != fmt.Sprintf("%d", configuration.RetentionDays) {
			return fmt.Errorf("the data source should report %d days, but reports %s", configuration.RetentionDays, days)
		}

		return nil
	}
}
