package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func openTelemetryTraceFileExportAdversarialConfig(name string, enabled bool, megabytes, days int64) string {
	return fmt.Sprintf(`
resource "octopusdeploy_open_telemetry_trace_file_export_configuration" %q {
  enabled                    = %t
  max_storage_size_megabytes = %d
  retention_days             = %d
}
`, name, enabled, megabytes, days)
}

// Any import ID was silently accepted before: Read ignores the ID and
// fetches the singleton, so importing "bogus" adopted the instance's
// configuration and rewrote the ID in state.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialImportRefusesWrongID(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	for _, id := range []string{"bogus", "opentelemetry-trace-file-export/extra", "Spaces-1", "Opentelemetry-Trace-File-Export"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
					Config:    testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, 7),
				},
				{
					ResourceName:  "octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance",
					ImportState:   true,
					ImportStateId: id,
					ExpectError:   regexp.MustCompile(`unexpected ID for OpenTelemetry trace file export configuration`),
				},
			},
		})
	}
}

// Two resources for the one singleton undid each other in every apply,
// without an error: Octopus replaces all three settings with every write
// and checks no version of the configuration, so both of two overlapping
// writes are answered with the settings it accepted last.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resourceNameA := "octopusdeploy_open_telemetry_trace_file_export_configuration.a"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config: openTelemetryTraceFileExportAdversarialConfig("a", false, 250, 7) +
					openTelemetryTraceFileExportAdversarialConfig("b", true, 500, 0),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`another resource gives .* a different value`),
			},
			// Identical resources agree, so they are allowed.
			{
				Config: openTelemetryTraceFileExportAdversarialConfig("a", false, 250, 7) +
					openTelemetryTraceFileExportAdversarialConfig("b", false, 250, 7),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(false, 250, 7),
					resource.TestCheckResourceAttr(resourceNameA, "retention_days", "7"),
				),
			},
		},
	})
}

// Octopus stores an age beyond the days between the year 1 and today, and
// reports it like any other, but the computation of every trace file's age
// then falls before the year 1 and throws, which Octopus catches and logs:
// every later cleanup of the instance fails the same way, and neither the
// age limit nor the storage budget removes a trace file again. The provider
// refuses such an age at plan time, where the instance is left alone.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialRefusesAnAgeCleanupCannotCompute(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	for _, days := range []int64{730001, 739975, 739976, 1000000, 2147483647} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone,
			Steps: []resource.TestStep{
				{
					PreConfig:   testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
					Config:      testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, days),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`must be at most 730000`),
				},
			},
		})
	}
}

// Octopus parses both numbers as 32-bit integers and refuses anything
// larger with an error of the JSON it is written in, at apply time - after
// the resource is created and the instance is untouched. The provider
// refuses one at plan time instead.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialRefusesValuesOctopusCannotRead(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	cases := []struct {
		config string
		expect string
	}{
		{testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 2147483648, 0), `must be at most 2147483647`},
		{testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 3000000000, 0), `must be at most 2147483647`},
		{testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, 2147483648), `must be at most 730000`},
	}

	for _, testCase := range cases {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone,
			Steps: []resource.TestStep{
				{
					PreConfig:   testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
					Config:      testCase.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(testCase.expect),
				},
			},
		})
	}
}

// The largest values the provider lets through are the largest the
// instance accepts and its cleanup can compute, so a configuration at the
// boundary writes rather than being refused.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialAcceptsTheBoundaries(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resourceName := "octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 2147483647, 730000),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(false, 2147483647, 730000),
					resource.TestCheckResourceAttr(resourceName, "max_storage_size_megabytes", "2147483647"),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "730000"),
				),
			},
		},
	})
}

// A change made in Octopus after the resource was written must show in the
// next plan, not be silently kept: Read reports what the instance holds.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialOutOfBandChangeShown(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, 7),
				Check:     testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(false, 250, 7),
			},
			{
				PreConfig: func() {
					_, err := modifyOpenTelemetryTraceFileExportConfiguration(octoClient, &openTelemetryTraceFileExportConfiguration{
						Enabled:                 true,
						MaxStorageSizeMegabytes: 500,
						RetentionDays:           0,
					})
					require.NoError(t, err)
				},
				Config:             testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, 7),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// Destroy leaves the singleton in Octopus: there is no DELETE, and the
// configuration survives the resource.
func TestAccOpenTelemetryTraceFileExportConfigurationAdversarialDestroyLeavesConfiguration(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, 7),
				Check:     testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(false, 250, 7),
			},
			{
				Config:  testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 250, 7),
				Destroy: true,
				Check: func(*terraform.State) error {
					return testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(false, 250, 7)(nil)
				},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			return testAccCheckOpenTelemetryTraceFileExportConfigurationRestored(nil)
		},
	})
}

// The provider's upper bounds are the ones the instance accepts and its
// cleanup can compute: 250 MB is the smallest budget Octopus reads, the
// budget cannot be larger than the 32-bit number Octopus parses it as, and
// the age cannot be larger than the days between the year 1 and today,
// beyond which Octopus's cleanup of the instance throws instead of running.
func TestOpenTelemetryTraceFileExportConfigurationMaximums(t *testing.T) {
	require.Equal(t, int64(2147483647), int64(schemas.OpenTelemetryTraceFileExportConfigurationMaximumStorageSizeMegabytes))
	require.Equal(t, int64(730000), int64(schemas.OpenTelemetryTraceFileExportConfigurationMaximumRetentionDays))
}
