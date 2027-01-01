package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// openTelemetryTraceFileExportConfigurationHeld holds what the instance reported
// before the tests of this resource wrote to it. The instance has one trace file
// export configuration and every space shares it, so these tests put it back the
// way they found it, which they can do for the three settings of it because
// Octopus reads nothing else of a write.
var openTelemetryTraceFileExportConfigurationHeld *openTelemetryTraceFileExportConfiguration

// The instance holds one trace file export configuration, so these tests write
// it, change it and put it back at the end of each one.
func TestAccOpenTelemetryTraceFileExportConfiguration(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resourceName := "octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationConfig(true, 250, 7),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(true, 250, 7),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.OpenTelemetryTraceFileExportConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "max_storage_size_megabytes", "250"),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "7"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.OpenTelemetryTraceFileExportConfigurationID,
				ImportStateVerify: true,
			},
			// Any one of the settings can be changed, and Octopus reads all three
			// of every request it accepts, so the settings a change leaves as they
			// are keep their values.
			{
				Config: testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 500, 0),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(false, 500, 0),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "max_storage_size_megabytes", "500"),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "0"),
				),
			},
		},
	})
}

// A configuration of this type names no settings at all and is still written a
// whole three of them, because Octopus requires every setting of a request it
// accepts, so what such a configuration holds is what the instance already held.
func TestAccOpenTelemetryTraceFileExportConfigurationKeepsWhatTheInstanceHolds(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resourceName := "octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationUnchanged(),
					testAccCheckOpenTelemetryTraceFileExportConfigurationAsHeld(resourceName),
				),
			},
			// A configuration that stops naming what it wrote keeps what it wrote
			// rather than settling on a value of the provider's own.
			{
				Config: testAccOpenTelemetryTraceFileExportConfigurationConfig(true, 300, 2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(true, 300, 2),
				),
			},
			{
				Config: testAccOpenTelemetryTraceFileExportConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(true, 300, 2),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "max_storage_size_megabytes", "300"),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "2"),
				),
			},
		},
	})
}

// Octopus requires all three settings of every request it accepts, so a request
// naming one of them has to be completed by the provider, which it completes with
// what the instance already holds. That is what lets a change to the age of the
// trace files land without the export being switched off, and a change to the
// export land without the storage budget of the instance being reset.
func TestAccOpenTelemetryTraceFileExportConfigurationNamesOneSettingOfThree(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resourceName := "octopusdeploy_open_telemetry_trace_file_export_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:    testAccOpenTelemetryTraceFileExportConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationUnchanged(),
					testAccCheckOpenTelemetryTraceFileExportConfigurationAsHeld(resourceName),
				),
			},
			{
				Config: testAccOpenTelemetryTraceFileExportConfigurationAgeOnlyConfig(5),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationAgeAndWhatTheInstanceHeldOtherwise(5),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "5"),
				),
			},
			{
				Config: testAccOpenTelemetryTraceFileExportConfigurationEnabledOnlyConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOpenTelemetryTraceFileExportConfigurationExportAndWhatTheInstanceHeldOtherwise(false, 5),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
				),
			},
		},
	})
}

// Octopus refuses a storage budget below 250 MB with an error of the request
// rather than with a configuration saying so, and the provider refuses one before
// asking, which leaves the configuration of the instance alone.
func TestAccOpenTelemetryTraceFileExportConfigurationRefusesASmallStorageBudget(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:      testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 100, 0),
				ExpectError: regexp.MustCompile(`(?i)value\s+must\s+be\s+at\s+least\s+250`),
			},
		},
	})
}

// Octopus refuses a negative age for the trace files of the instance, and reads
// no age at all as asking for an age of zero, so the provider refuses a negative
// age before asking, which leaves the configuration of the instance alone.
func TestAccOpenTelemetryTraceFileExportConfigurationRefusesANegativeAge(t *testing.T) {
	parallelExclusive(t, "open_telemetry_trace_file_export_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotOpenTelemetryTraceFileExportConfiguration,
				Config:      testAccOpenTelemetryTraceFileExportConfigurationConfig(false, 500, -1),
				ExpectError: regexp.MustCompile(`(?i)value\s+must\s+be\s+at\s+least\s+0`),
			},
		},
	})
}

// The smallest storage budget the provider accepts is the smallest Octopus
// accepts, so a budget the provider lets through is not one the instance refuses.
func TestOpenTelemetryTraceFileExportConfigurationMinimums(t *testing.T) {
	require.Equal(t, int64(250), int64(schemas.OpenTelemetryTraceFileExportConfigurationMinimumStorageSizeMegabytes))
	require.Equal(t, int64(0), int64(schemas.OpenTelemetryTraceFileExportConfigurationMinimumRetentionDays))
}

func TestOpenTelemetryTraceFileExportConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/configuration/open-telemetry-trace-file-export", openTelemetryTraceFileExportConfigurationPath())
}

func TestOpenTelemetryTraceFileExportConfigurationRequest(t *testing.T) {
	// A configuration names all three of the settings Octopus requires of every
	// request it accepts. There is no ID among them because Octopus reads no ID
	// of this configuration from anything.
	request := openTelemetryTraceFileExportConfigurationRequest(&schemas.OpenTelemetryTraceFileExportConfigurationResourceModel{
		Enabled:                 types.BoolValue(true),
		MaxStorageSizeMegabytes: types.Int64Value(250),
		RetentionDays:           types.Int64Value(7),
	})

	require.True(t, request.Enabled)
	require.Equal(t, int64(250), request.MaxStorageSizeMegabytes)
	require.Equal(t, int64(7), request.RetentionDays)
}

func TestFlattenOpenTelemetryTraceFileExportConfiguration(t *testing.T) {
	model := schemas.OpenTelemetryTraceFileExportConfigurationResourceModel{}

	flattenOpenTelemetryTraceFileExportConfiguration(&openTelemetryTraceFileExportConfiguration{
		Enabled:                 true,
		MaxStorageSizeMegabytes: 640,
		RetentionDays:           3,
	}, &model)

	require.Equal(t, schemas.OpenTelemetryTraceFileExportConfigurationID, model.ID.ValueString())
	require.True(t, model.Enabled.ValueBool())
	require.Equal(t, int64(640), model.MaxStorageSizeMegabytes.ValueInt64())
	require.Equal(t, int64(3), model.RetentionDays.ValueInt64())
}

func TestFlattenOpenTelemetryTraceFileExportConfigurationDataSource(t *testing.T) {
	data := flattenOpenTelemetryTraceFileExportConfigurationDataSource(&openTelemetryTraceFileExportConfiguration{
		Enabled:                 false,
		MaxStorageSizeMegabytes: 500,
		RetentionDays:           0,
	})

	require.Equal(t, schemas.OpenTelemetryTraceFileExportConfigurationID, data.ID.ValueString())
	require.False(t, data.Enabled.ValueBool())
	require.Equal(t, int64(500), data.MaxStorageSizeMegabytes.ValueInt64())
	require.Equal(t, int64(0), data.RetentionDays.ValueInt64())
}

// testAccSnapshotOpenTelemetryTraceFileExportConfiguration remembers what the
// instance holds before a test writes to it, because the instance holds one trace
// file export configuration for every space it has.
func testAccSnapshotOpenTelemetryTraceFileExportConfiguration() {
	if octoClient == nil {
		return
	}

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the OpenTelemetry trace file export configuration before changing it: %s", err))
	}

	openTelemetryTraceFileExportConfigurationHeld = configuration
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationRestored puts the trace
// file export configuration of the instance back as it was found, and fails when
// that did not take.
func testAccCheckOpenTelemetryTraceFileExportConfigurationRestored(_ *terraform.State) error {
	if openTelemetryTraceFileExportConfigurationHeld == nil {
		return fmt.Errorf("the OpenTelemetry trace file export configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifyOpenTelemetryTraceFileExportConfiguration(octoClient, openTelemetryTraceFileExportConfigurationHeld); err != nil {
		return fmt.Errorf("error restoring the OpenTelemetry trace file export configuration: %s", err)
	}

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
	}

	if diff := openTelemetryTraceFileExportConfigurationDifference(openTelemetryTraceFileExportConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the OpenTelemetry trace file export configuration was not restored: %s", diff)
	}

	return nil
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone asks the instance
// at the end of a test whether it still holds what it held before the test began,
// which is what a test refused before it wrote anything leaves behind.
func testAccCheckOpenTelemetryTraceFileExportConfigurationLeftAlone(_ *terraform.State) error {
	if openTelemetryTraceFileExportConfigurationHeld == nil {
		return fmt.Errorf("the OpenTelemetry trace file export configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
	}

	if diff := openTelemetryTraceFileExportConfigurationDifference(openTelemetryTraceFileExportConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the OpenTelemetry trace file export configuration should have been left alone: %s", diff)
	}

	return nil
}

// openTelemetryTraceFileExportConfigurationDifference names the settings of two
// configurations that an instance does not report the same way. The three it
// compares are the three a write changes: Octopus reports nothing else of this
// configuration, and holds no ID of it worth comparing.
func openTelemetryTraceFileExportConfigurationDifference(expected *openTelemetryTraceFileExportConfiguration, actual *openTelemetryTraceFileExportConfiguration) string {
	difference := ""

	if expected.Enabled != actual.Enabled {
		difference += fmt.Sprintf(" Enabled should be %t but is %t,", expected.Enabled, actual.Enabled)
	}

	if expected.MaxStorageSizeMegabytes != actual.MaxStorageSizeMegabytes {
		difference += fmt.Sprintf(" MaxStorageSizeMegabytes should be %d but is %d,", expected.MaxStorageSizeMegabytes, actual.MaxStorageSizeMegabytes)
	}

	if expected.RetentionDays != actual.RetentionDays {
		difference += fmt.Sprintf(" RetentionDays should be %d but is %d,", expected.RetentionDays, actual.RetentionDays)
	}

	return difference
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationUnchanged asks the instance
// whether it still holds what it was captured as holding before a test wrote to
// it.
func testAccCheckOpenTelemetryTraceFileExportConfigurationUnchanged() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if openTelemetryTraceFileExportConfigurationHeld == nil {
			return fmt.Errorf("the OpenTelemetry trace file export configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
		}

		if diff := openTelemetryTraceFileExportConfigurationDifference(openTelemetryTraceFileExportConfigurationHeld, configuration); diff != "" {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should not have changed: %s", diff)
		}

		return nil
	}
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationSettings asks the instance
// what it was told about the traces it exports to files.
func testAccCheckOpenTelemetryTraceFileExportConfigurationSettings(enabled bool, megabytes int64, days int64) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
		}

		if configuration.Enabled != enabled {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should hold enabled %t, but holds %t", enabled, configuration.Enabled)
		}

		if configuration.MaxStorageSizeMegabytes != megabytes {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should hold %d megabytes, but holds %d", megabytes, configuration.MaxStorageSizeMegabytes)
		}

		if configuration.RetentionDays != days {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should hold %d days, but holds %d", days, configuration.RetentionDays)
		}

		return nil
	}
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationAgeAndWhatTheInstanceHeld-
// Otherwise asks the instance whether it keeps its trace files for the age it was
// told to while keeping the export and the storage budget it was found holding,
// which is what a configuration naming only the age leaves behind: the provider
// has to name all three because Octopus requires them of a request, and what it
// names the other two with is what the instance already held.
func testAccCheckOpenTelemetryTraceFileExportConfigurationAgeAndWhatTheInstanceHeldOtherwise(days int64) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if openTelemetryTraceFileExportConfigurationHeld == nil {
			return fmt.Errorf("the OpenTelemetry trace file export configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
		}

		if configuration.RetentionDays != days {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should hold %d days, but holds %d", days, configuration.RetentionDays)
		}

		if configuration.Enabled != openTelemetryTraceFileExportConfigurationHeld.Enabled {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should still hold enabled %t, but holds %t", openTelemetryTraceFileExportConfigurationHeld.Enabled, configuration.Enabled)
		}

		if configuration.MaxStorageSizeMegabytes != openTelemetryTraceFileExportConfigurationHeld.MaxStorageSizeMegabytes {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should still hold %d megabytes, but holds %d", openTelemetryTraceFileExportConfigurationHeld.MaxStorageSizeMegabytes, configuration.MaxStorageSizeMegabytes)
		}

		return nil
	}
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationExportAndWhatTheInstance-
// HeldOtherwise asks the instance whether it exports traces as it was told to
// while keeping the age and the storage budget it was found holding, which is
// what a configuration naming only the export leaves behind.
func testAccCheckOpenTelemetryTraceFileExportConfigurationExportAndWhatTheInstanceHeldOtherwise(enabled bool, days int64) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if openTelemetryTraceFileExportConfigurationHeld == nil {
			return fmt.Errorf("the OpenTelemetry trace file export configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getOpenTelemetryTraceFileExportConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving OpenTelemetry trace file export configuration: %s", err)
		}

		if configuration.Enabled != enabled {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should hold enabled %t, but holds %t", enabled, configuration.Enabled)
		}

		if configuration.RetentionDays != days {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should still hold %d days, but holds %d", days, configuration.RetentionDays)
		}

		if configuration.MaxStorageSizeMegabytes != openTelemetryTraceFileExportConfigurationHeld.MaxStorageSizeMegabytes {
			return fmt.Errorf("the OpenTelemetry trace file export configuration should still hold %d megabytes, but holds %d", openTelemetryTraceFileExportConfigurationHeld.MaxStorageSizeMegabytes, configuration.MaxStorageSizeMegabytes)
		}

		return nil
	}
}

// testAccCheckOpenTelemetryTraceFileExportConfigurationAsHeld asks the state to
// hold what the instance was holding before anything was written to it, which is
// what a configuration naming no settings of its own is written back.
func testAccCheckOpenTelemetryTraceFileExportConfigurationAsHeld(resourceName string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrWith(resourceName, "enabled", func(value string) error {
			if value != fmt.Sprintf("%t", openTelemetryTraceFileExportConfigurationHeld.Enabled) {
				return fmt.Errorf("the state should hold the enabled the instance held, %q, but holds %q", fmt.Sprintf("%t", openTelemetryTraceFileExportConfigurationHeld.Enabled), value)
			}

			return nil
		}),
		resource.TestCheckResourceAttrWith(resourceName, "max_storage_size_megabytes", func(value string) error {
			if value != fmt.Sprintf("%d", openTelemetryTraceFileExportConfigurationHeld.MaxStorageSizeMegabytes) {
				return fmt.Errorf("the state should hold the storage budget the instance held, %d, but holds %s", openTelemetryTraceFileExportConfigurationHeld.MaxStorageSizeMegabytes, value)
			}

			return nil
		}),
		resource.TestCheckResourceAttrWith(resourceName, "retention_days", func(value string) error {
			if value != fmt.Sprintf("%d", openTelemetryTraceFileExportConfigurationHeld.RetentionDays) {
				return fmt.Errorf("the state should hold the age the instance held, %d, but holds %s", openTelemetryTraceFileExportConfigurationHeld.RetentionDays, value)
			}

			return nil
		}),
	)
}

func testAccOpenTelemetryTraceFileExportConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "acceptance" {}
`
}

// testAccOpenTelemetryTraceFileExportConfigurationAgeOnlyConfig names one of the
// three settings Octopus requires, leaving the other two to be written from the
// state, or from the instance when a state holds nothing yet.
func testAccOpenTelemetryTraceFileExportConfigurationAgeOnlyConfig(days int64) string {
	return fmt.Sprintf(`
resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "acceptance" {
  retention_days = %d
}
`, days)
}

// testAccOpenTelemetryTraceFileExportConfigurationEnabledOnlyConfig names the
// export alone, which is the setting Octopus would otherwise read as asking for
// nothing at all.
func testAccOpenTelemetryTraceFileExportConfigurationEnabledOnlyConfig(enabled bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "acceptance" {
  enabled = %t
}
`, enabled)
}

func testAccOpenTelemetryTraceFileExportConfigurationConfig(enabled bool, megabytes int64, days int64) string {
	return fmt.Sprintf(`
resource "octopusdeploy_open_telemetry_trace_file_export_configuration" "acceptance" {
  enabled                    = %t
  max_storage_size_megabytes = %d
  retention_days             = %d
}
`, enabled, megabytes, days)
}
