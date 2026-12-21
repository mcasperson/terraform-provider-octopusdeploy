package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// telemetryConfigurationHeld holds what the instance reported before the tests
// of this resource wrote to it. The instance has one telemetry configuration and
// every space shares it, so these tests put it back the way they found it, which
// they can do for the two settings of it because Octopus reads nothing else of a
// write.
var telemetryConfigurationHeld *telemetryConfiguration

// The instance holds one telemetry configuration, so these tests write it,
// change it and put it back at the end of each one.
func TestAccTelemetryConfiguration(t *testing.T) {
	resourceName := "octopusdeploy_telemetry_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationConfig(false, "UsageOnly"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationSettings(false, "UsageOnly"),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.TelemetryConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "mode", "UsageOnly"),
					resource.TestCheckResourceAttrSet(resourceName, "show_as_new_until"),
					resource.TestCheckResourceAttr(resourceName, "is_telemetry_enforced", "false"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.TelemetryConfigurationID,
				ImportStateVerify: true,
			},
			// Either setting can be changed, and Octopus reads both of every
			// request it accepts, so the setting a change leaves as it is keeps
			// its value.
			{
				Config: testAccTelemetryConfigurationConfig(true, "All"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationSettings(true, "All"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "mode", "All"),
				),
			},
		},
	})
}

// A configuration of this type names no settings at all and is still written a
// whole pair of settings, because Octopus reads a request naming no reporting
// flag as asking for reporting to stop, so what such a configuration holds is
// what the instance already held.
func TestAccTelemetryConfigurationKeepsWhatTheInstanceHolds(t *testing.T) {
	resourceName := "octopusdeploy_telemetry_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationUnchanged(),
					testAccCheckTelemetryConfigurationAsHeld(resourceName),
				),
			},
			// A configuration that stops naming what it wrote keeps what it wrote
			// rather than settling on a value of the provider's own.
			{
				Config: testAccTelemetryConfigurationConfig(false, "All"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationSettings(false, "All"),
				),
			},
			{
				Config: testAccTelemetryConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationSettings(false, "All"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "mode", "All"),
				),
			},
		},
	})
}

// Octopus reads a request naming only the mode as asking to keep the reporting
// flag it holds, but reads a request naming only the reporting flag as asking for
// reporting to stop, so the provider names both whatever a configuration names,
// which is what lets a lone change to the mode land without the reporting flag
// being turned off, and a lone change to the flag land without the mode moving.
func TestAccTelemetryConfigurationNamesOneSettingOfTwo(t *testing.T) {
	resourceName := "octopusdeploy_telemetry_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationUnchanged(),
					testAccCheckTelemetryConfigurationAsHeld(resourceName),
				),
			},
			{
				Config: testAccTelemetryConfigurationModeOnlyConfig("UsageOnly"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationModeAndTheFlagTheInstanceHeld("UsageOnly"),
					resource.TestCheckResourceAttr(resourceName, "mode", "UsageOnly"),
				),
			},
			{
				Config: testAccTelemetryConfigurationEnabledOnlyConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckTelemetryConfigurationFlagAndTheModeTheInstanceHeld(false, "UsageOnly"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
				),
			},
		},
	})
}

// Octopus silently keeps the mode it holds when it is sent one it does not know,
// and the provider refuses one before asking, which leaves the configuration of
// the instance alone.
func TestAccTelemetryConfigurationRefusesAnUnknownMode(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotTelemetryConfiguration,
				Config:      testAccTelemetryConfigurationConfig(true, "Everything"),
				ExpectError: regexp.MustCompile(`(?i)mode\s+value\s+must\s+be\s+one\s+of`),
			},
		},
	})
}

func TestTelemetryConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/telemetryconfiguration", telemetryConfigurationPath())
}

func TestTelemetryConfigurationRequest(t *testing.T) {
	// A configuration names both of the settings Octopus reads with every
	// request, because a request naming no reporting flag is read as asking for
	// reporting to stop. The enforcement flag, the fixed ID and the date the
	// configuration stopped being new are not among the settings it reads.
	request := telemetryConfigurationRequest(&schemas.TelemetryConfigurationResourceModel{
		Enabled: types.BoolValue(false),
		Mode:    types.StringValue("UsageOnly"),
	})

	require.False(t, request.Enabled)
	require.Equal(t, "UsageOnly", request.Mode)
	require.Empty(t, request.ID)
	require.False(t, request.IsTelemetryEnforced)
	require.True(t, request.ShowAsNewUntil.IsZero())
}

func TestFlattenTelemetryConfiguration(t *testing.T) {
	held, err := time.Parse(time.RFC3339, "2026-12-09T23:51:34.474+00:00")
	require.NoError(t, err)

	model := schemas.TelemetryConfigurationResourceModel{}

	flattenTelemetryConfiguration(&telemetryConfiguration{
		Enabled:             false,
		ID:                  schemas.TelemetryConfigurationID,
		IsTelemetryEnforced: true,
		Mode:                "UsageOnly",
		ShowAsNewUntil:      held,
	}, &model)

	require.Equal(t, schemas.TelemetryConfigurationID, model.ID.ValueString())
	require.False(t, model.Enabled.ValueBool())
	require.True(t, model.IsTelemetryEnforced.ValueBool())
	require.Equal(t, "UsageOnly", model.Mode.ValueString())
	require.Equal(t, held.Format(time.RFC3339), model.ShowAsNewUntil.ValueString())
}

func TestFlattenTelemetryConfigurationDataSource(t *testing.T) {
	held, err := time.Parse(time.RFC3339, "2026-12-09T23:51:34.474+00:00")
	require.NoError(t, err)

	data := flattenTelemetryConfigurationDataSource(&telemetryConfiguration{
		Enabled:             true,
		ID:                  schemas.TelemetryConfigurationID,
		IsTelemetryEnforced: false,
		Mode:                "All",
		ShowAsNewUntil:      held,
	})

	require.Equal(t, schemas.TelemetryConfigurationID, data.ID.ValueString())
	require.True(t, data.Enabled.ValueBool())
	require.False(t, data.IsTelemetryEnforced.ValueBool())
	require.Equal(t, "All", data.Mode.ValueString())
	require.Equal(t, held.Format(time.RFC3339), data.ShowAsNewUntil.ValueString())
}

// testAccSnapshotTelemetryConfiguration remembers what the instance holds before
// a test writes to it, because the instance holds one telemetry configuration for
// every space it has.
func testAccSnapshotTelemetryConfiguration() {
	if octoClient == nil {
		return
	}

	configuration, err := getTelemetryConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the telemetry configuration before changing it: %s", err))
	}

	telemetryConfigurationHeld = configuration
}

// testAccCheckTelemetryConfigurationRestored puts the telemetry configuration of
// the instance back as it was found, and fails when that did not take.
func testAccCheckTelemetryConfigurationRestored(_ *terraform.State) error {
	if telemetryConfigurationHeld == nil {
		return fmt.Errorf("the telemetry configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifyTelemetryConfiguration(octoClient, telemetryConfigurationHeld); err != nil {
		return fmt.Errorf("error restoring the telemetry configuration: %s", err)
	}

	configuration, err := getTelemetryConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving telemetry configuration: %s", err)
	}

	if diff := telemetryConfigurationDifference(telemetryConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the telemetry configuration was not restored: %s", diff)
	}

	return nil
}

// testAccCheckTelemetryConfigurationLeftAlone asks the instance at the end of a
// test whether it still holds what it held before the test began, which is what a
// test refused before it wrote anything leaves behind.
func testAccCheckTelemetryConfigurationLeftAlone(_ *terraform.State) error {
	if telemetryConfigurationHeld == nil {
		return fmt.Errorf("the telemetry configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getTelemetryConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving telemetry configuration: %s", err)
	}

	if diff := telemetryConfigurationDifference(telemetryConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the telemetry configuration should have been left alone: %s", diff)
	}

	return nil
}

// telemetryConfigurationDifference names the settings of two configurations that
// an instance does not report the same way. The two it compares are the two a
// write changes: the licence enforcement comes from the licence rather than from
// anything written, and Octopus moves the date a configuration stopped being
// presented as new of its own accord.
func telemetryConfigurationDifference(expected *telemetryConfiguration, actual *telemetryConfiguration) string {
	difference := ""

	if expected.Enabled != actual.Enabled {
		difference += fmt.Sprintf(" Enabled should be %t but is %t,", expected.Enabled, actual.Enabled)
	}

	if expected.Mode != actual.Mode {
		difference += fmt.Sprintf(" Mode should be %s but is %s,", expected.Mode, actual.Mode)
	}

	return difference
}

// testAccCheckTelemetryConfigurationUnchanged asks the instance whether it still
// holds what it was captured as holding before a test wrote to it.
func testAccCheckTelemetryConfigurationUnchanged() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if telemetryConfigurationHeld == nil {
			return fmt.Errorf("the telemetry configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getTelemetryConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving telemetry configuration: %s", err)
		}

		if diff := telemetryConfigurationDifference(telemetryConfigurationHeld, configuration); diff != "" {
			return fmt.Errorf("the telemetry configuration should not have changed: %s", diff)
		}

		return nil
	}
}

// testAccCheckTelemetryConfigurationSettings asks the instance what reporting it
// was told to do.
func testAccCheckTelemetryConfigurationSettings(enabled bool, mode string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getTelemetryConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving telemetry configuration: %s", err)
		}

		if configuration.Enabled != enabled {
			return fmt.Errorf("the telemetry configuration should hold enabled %t, but holds %t", enabled, configuration.Enabled)
		}

		if configuration.Mode != mode {
			return fmt.Errorf("the telemetry configuration should hold mode %q, but holds %q", mode, configuration.Mode)
		}

		return nil
	}
}

// testAccCheckTelemetryConfigurationModeAndTheFlagTheInstanceHeld asks the
// instance whether it reports what it was told to report while keeping the
// reporting flag it was found holding, which is what a configuration naming only
// the mode leaves behind: the provider has to name the flag because Octopus reads
// a request without one as asking for reporting to stop, and what it names it
// with is what the instance already held.
func testAccCheckTelemetryConfigurationModeAndTheFlagTheInstanceHeld(mode string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if telemetryConfigurationHeld == nil {
			return fmt.Errorf("the telemetry configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getTelemetryConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving telemetry configuration: %s", err)
		}

		if configuration.Mode != mode {
			return fmt.Errorf("the telemetry configuration should report %q, but reports %q", mode, configuration.Mode)
		}

		if configuration.Enabled != telemetryConfigurationHeld.Enabled {
			return fmt.Errorf("the telemetry configuration should still hold enabled %t, but holds %t", telemetryConfigurationHeld.Enabled, configuration.Enabled)
		}

		return nil
	}
}

// testAccCheckTelemetryConfigurationFlagAndTheModeTheInstanceHeld asks the
// instance whether it reports as it was told to while keeping the mode it was
// found holding, which is what a configuration naming only the reporting flag
// leaves behind: Octopus reads a request naming no mode as asking to keep the one
// it holds, and the provider names it anyway with what the instance already held.
func testAccCheckTelemetryConfigurationFlagAndTheModeTheInstanceHeld(enabled bool, mode string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if telemetryConfigurationHeld == nil {
			return fmt.Errorf("the telemetry configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getTelemetryConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving telemetry configuration: %s", err)
		}

		if configuration.Enabled != enabled {
			return fmt.Errorf("the telemetry configuration should hold enabled %t, but holds %t", enabled, configuration.Enabled)
		}

		if configuration.Mode != mode {
			return fmt.Errorf("the telemetry configuration should still hold mode %q, but holds %q", mode, configuration.Mode)
		}

		return nil
	}
}

// testAccCheckTelemetryConfigurationAsHeld asks the state to hold what the
// instance was holding before anything was written to it, which is what a
// configuration naming no settings of its own is written back.
func testAccCheckTelemetryConfigurationAsHeld(resourceName string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrWith(resourceName, "mode", func(value string) error {
			if value != telemetryConfigurationHeld.Mode {
				return fmt.Errorf("the state should hold the mode the instance held, %q, but holds %q", telemetryConfigurationHeld.Mode, value)
			}

			return nil
		}),
		resource.TestCheckResourceAttrWith(resourceName, "enabled", func(value string) error {
			if value != fmt.Sprintf("%t", telemetryConfigurationHeld.Enabled) {
				return fmt.Errorf("the state should hold the enabled the instance held, %q, but holds %q", fmt.Sprintf("%t", telemetryConfigurationHeld.Enabled), value)
			}

			return nil
		}),
	)
}

func testAccTelemetryConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_telemetry_configuration" "acceptance" {}
`
}

// testAccTelemetryConfigurationModeOnlyConfig names one of the two settings
// Octopus reads, leaving the other to be written from the state.
func testAccTelemetryConfigurationModeOnlyConfig(mode string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_telemetry_configuration" "acceptance" {
  mode = %q
}
`, mode)
}

// testAccTelemetryConfigurationEnabledOnlyConfig names the other of the two
// settings, which is the one Octopus defaults to off rather than keeping, so this
// is the configuration the provider has to complete.
func testAccTelemetryConfigurationEnabledOnlyConfig(enabled bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_telemetry_configuration" "acceptance" {
  enabled = %t
}
`, enabled)
}

func testAccTelemetryConfigurationConfig(enabled bool, mode string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_telemetry_configuration" "acceptance" {
  enabled = %t
  mode    = %q
}
`, enabled, mode)
}
