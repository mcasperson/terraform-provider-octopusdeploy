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

// upgradeConfigurationHeld holds what the instance reported before the tests of
// this resource wrote to it. The instance has one upgrade configuration and
// every space shares it, so these tests put it back the way they found it, which
// they can do for every property of it because Octopus reports them all.
var upgradeConfigurationHeld *upgradeConfiguration

// The instance holds one upgrade configuration, so these tests write it, change
// it and put it back at the end of each one.
func TestAccUpgradeConfiguration(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resourceName := "octopusdeploy_upgrade_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationConfig("NeverShow", false, false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationSettings("NeverShow", false, false),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.UpgradeConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "notification_mode", "NeverShow"),
					resource.TestCheckResourceAttr(resourceName, "allow_checking", "false"),
					resource.TestCheckResourceAttr(resourceName, "include_statistics", "false"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.UpgradeConfigurationID,
				ImportStateVerify: true,
			},
			// Every setting of the configuration can be changed, and Octopus
			// replaces the whole of it with each write, so the settings a change
			// leaves as they are keep their values.
			{
				Config: testAccUpgradeConfigurationConfig("ShowOnlyMajorMinor", true, true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationSettings("ShowOnlyMajorMinor", true, true),
					resource.TestCheckResourceAttr(resourceName, "notification_mode", "ShowOnlyMajorMinor"),
					resource.TestCheckResourceAttr(resourceName, "allow_checking", "true"),
					resource.TestCheckResourceAttr(resourceName, "include_statistics", "true"),
				),
			},
		},
	})
}

// A configuration of this type names no settings at all and is still written a
// whole configuration, because Octopus requires all three settings with every
// request it accepts, so what such a configuration holds is what the instance
// already held.
func TestAccUpgradeConfigurationKeepsWhatTheInstanceHolds(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resourceName := "octopusdeploy_upgrade_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationUnchanged(),
					testAccCheckUpgradeConfigurationAsHeld(resourceName),
				),
			},
			// A configuration that stops naming what it wrote keeps what it wrote
			// rather than settling on a value of the provider's own.
			{
				Config: testAccUpgradeConfigurationConfig("NeverShow", false, true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationSettings("NeverShow", false, true),
				),
			},
			{
				Config: testAccUpgradeConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationSettings("NeverShow", false, true),
					resource.TestCheckResourceAttr(resourceName, "notification_mode", "NeverShow"),
					resource.TestCheckResourceAttr(resourceName, "allow_checking", "false"),
					resource.TestCheckResourceAttr(resourceName, "include_statistics", "true"),
				),
			},
		},
	})
}

// Octopus requires a notification mode, a checking flag and a statistics flag
// with every request it accepts, so the provider writes the whole configuration
// even for a configuration naming one setting, which is what lets a lone change
// to that setting land without the other two being reset.
func TestAccUpgradeConfigurationNamesOneSettingOfMany(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resourceName := "octopusdeploy_upgrade_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationUnchanged(),
					testAccCheckUpgradeConfigurationAsHeld(resourceName),
				),
			},
			{
				Config: testAccUpgradeConfigurationModeOnlyConfig("ShowOnlyMajorMinor"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUpgradeConfigurationModeAndTheFlagsTheInstanceHeld("ShowOnlyMajorMinor"),
					resource.TestCheckResourceAttr(resourceName, "notification_mode", "ShowOnlyMajorMinor"),
				),
			},
		},
	})
}

// Octopus refuses a mode it does not know, and the provider refuses one before
// asking, which leaves the configuration of the instance alone.
func TestAccUpgradeConfigurationRefusesAnUnknownNotificationMode(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotUpgradeConfiguration,
				Config:      testAccUpgradeConfigurationConfig("Sometimes", true, true),
				ExpectError: regexp.MustCompile(`(?i)notification_mode\s+value\s+must\s+be\s+one\s+of`),
			},
		},
	})
}

func TestUpgradeConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/upgradeconfiguration", upgradeConfigurationPath())
}

func TestUpgradeConfigurationRequest(t *testing.T) {
	// A configuration names everything Octopus asks for with every request,
	// because Octopus replaces the whole of the configuration it holds. The ID
	// its singleton carries is not among the settings it asks for.
	request := upgradeConfigurationRequest(&schemas.UpgradeConfigurationResourceModel{
		AllowChecking:     types.BoolValue(false),
		IncludeStatistics: types.BoolValue(true),
		NotificationMode:  types.StringValue("ShowOnlyMajorMinor"),
	})

	require.False(t, request.AllowChecking)
	require.True(t, request.IncludeStatistics)
	require.Equal(t, "ShowOnlyMajorMinor", request.NotificationMode)
}

func TestFlattenUpgradeConfiguration(t *testing.T) {
	model := schemas.UpgradeConfigurationResourceModel{}

	flattenUpgradeConfiguration(&upgradeConfiguration{
		ID:                schemas.UpgradeConfigurationID,
		AllowChecking:     true,
		IncludeStatistics: false,
		NotificationMode:  "AlwaysShow",
	}, &model)

	require.Equal(t, schemas.UpgradeConfigurationID, model.ID.ValueString())
	require.True(t, model.AllowChecking.ValueBool())
	require.False(t, model.IncludeStatistics.ValueBool())
	require.Equal(t, "AlwaysShow", model.NotificationMode.ValueString())
}

func TestFlattenUpgradeConfigurationDataSource(t *testing.T) {
	data := flattenUpgradeConfigurationDataSource(&upgradeConfiguration{
		ID:                schemas.UpgradeConfigurationID,
		AllowChecking:     false,
		IncludeStatistics: true,
		NotificationMode:  "NeverShow",
	})

	require.Equal(t, schemas.UpgradeConfigurationID, data.ID.ValueString())
	require.False(t, data.AllowChecking.ValueBool())
	require.True(t, data.IncludeStatistics.ValueBool())
	require.Equal(t, "NeverShow", data.NotificationMode.ValueString())
}

// testAccSnapshotUpgradeConfiguration remembers what the instance holds before a
// test writes to it, because the instance holds one upgrade configuration for
// every space it has.
func testAccSnapshotUpgradeConfiguration() {
	if octoClient == nil {
		return
	}

	configuration, err := getUpgradeConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the upgrade configuration before changing it: %s", err))
	}

	upgradeConfigurationHeld = configuration
}

// testAccCheckUpgradeConfigurationRestored puts the upgrade configuration of the
// instance back as it was found, and fails when that did not take.
func testAccCheckUpgradeConfigurationRestored(_ *terraform.State) error {
	if upgradeConfigurationHeld == nil {
		return fmt.Errorf("the upgrade configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifyUpgradeConfiguration(octoClient, upgradeConfigurationHeld); err != nil {
		return fmt.Errorf("error restoring the upgrade configuration: %s", err)
	}

	configuration, err := getUpgradeConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving upgrade configuration: %s", err)
	}

	if diff := upgradeConfigurationDifference(upgradeConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the upgrade configuration was not restored: %s", diff)
	}

	return nil
}

// testAccCheckUpgradeConfigurationLeftAlone asks the instance at the end of a
// test whether it still holds what it held before the test began, which is what
// a test refused before it wrote anything leaves behind.
func testAccCheckUpgradeConfigurationLeftAlone(_ *terraform.State) error {
	if upgradeConfigurationHeld == nil {
		return fmt.Errorf("the upgrade configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getUpgradeConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving upgrade configuration: %s", err)
	}

	if diff := upgradeConfigurationDifference(upgradeConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the upgrade configuration should have been left alone: %s", diff)
	}

	return nil
}

// upgradeConfigurationDifference names the properties of two configurations that
// an instance does not report the same way.
func upgradeConfigurationDifference(expected *upgradeConfiguration, actual *upgradeConfiguration) string {
	difference := ""

	if expected.AllowChecking != actual.AllowChecking {
		difference += fmt.Sprintf(" AllowChecking should be %t but is %t,", expected.AllowChecking, actual.AllowChecking)
	}

	if expected.IncludeStatistics != actual.IncludeStatistics {
		difference += fmt.Sprintf(" IncludeStatistics should be %t but is %t,", expected.IncludeStatistics, actual.IncludeStatistics)
	}

	if expected.NotificationMode != actual.NotificationMode {
		difference += fmt.Sprintf(" NotificationMode should be %s but is %s,", expected.NotificationMode, actual.NotificationMode)
	}

	return difference
}

// testAccCheckUpgradeConfigurationUnchanged asks the instance whether it still
// holds what it was captured as holding before a test wrote to it.
func testAccCheckUpgradeConfigurationUnchanged() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if upgradeConfigurationHeld == nil {
			return fmt.Errorf("the upgrade configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getUpgradeConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving upgrade configuration: %s", err)
		}

		if diff := upgradeConfigurationDifference(upgradeConfigurationHeld, configuration); diff != "" {
			return fmt.Errorf("the upgrade configuration should not have changed: %s", diff)
		}

		return nil
	}
}

// testAccCheckUpgradeConfigurationSettings asks the instance what policy it holds
// for the upgrades of itself it looks for and announces.
func testAccCheckUpgradeConfigurationSettings(notificationMode string, allowChecking bool, includeStatistics bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getUpgradeConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving upgrade configuration: %s", err)
		}

		if configuration.NotificationMode != notificationMode {
			return fmt.Errorf("the upgrade configuration should hold notification_mode %q, but holds %q", notificationMode, configuration.NotificationMode)
		}

		if configuration.AllowChecking != allowChecking {
			return fmt.Errorf("the upgrade configuration should hold allow_checking %t, but holds %t", allowChecking, configuration.AllowChecking)
		}

		if configuration.IncludeStatistics != includeStatistics {
			return fmt.Errorf("the upgrade configuration should hold include_statistics %t, but holds %t", includeStatistics, configuration.IncludeStatistics)
		}

		return nil
	}
}

// testAccCheckUpgradeConfigurationModeAndTheFlagsTheInstanceHeld asks the
// instance whether it shows the notifications it was told to show while keeping
// the two flags it was found holding, which is what a configuration naming only
// the mode leaves behind: the provider has to name the flags because Octopus
// requires all three settings with every request, and what it names them with is
// what the instance already held.
func testAccCheckUpgradeConfigurationModeAndTheFlagsTheInstanceHeld(notificationMode string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if upgradeConfigurationHeld == nil {
			return fmt.Errorf("the upgrade configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getUpgradeConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving upgrade configuration: %s", err)
		}

		if configuration.NotificationMode != notificationMode {
			return fmt.Errorf("the upgrade configuration should show notifications %q, but shows them %q", notificationMode, configuration.NotificationMode)
		}

		if configuration.AllowChecking != upgradeConfigurationHeld.AllowChecking {
			return fmt.Errorf("the upgrade configuration should still hold allow_checking %t, but holds %t", upgradeConfigurationHeld.AllowChecking, configuration.AllowChecking)
		}

		if configuration.IncludeStatistics != upgradeConfigurationHeld.IncludeStatistics {
			return fmt.Errorf("the upgrade configuration should still hold include_statistics %t, but holds %t", upgradeConfigurationHeld.IncludeStatistics, configuration.IncludeStatistics)
		}

		return nil
	}
}

// testAccCheckUpgradeConfigurationAsHeld asks the state to hold what the instance
// was holding before anything was written to it, which is what a configuration
// naming no settings of its own is written back.
func testAccCheckUpgradeConfigurationAsHeld(resourceName string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrWith(resourceName, "notification_mode", func(value string) error {
			if value != upgradeConfigurationHeld.NotificationMode {
				return fmt.Errorf("the state should hold the notification mode the instance held, %q, but holds %q", upgradeConfigurationHeld.NotificationMode, value)
			}

			return nil
		}),
		resource.TestCheckResourceAttrWith(resourceName, "allow_checking", func(value string) error {
			if value != fmt.Sprintf("%t", upgradeConfigurationHeld.AllowChecking) {
				return fmt.Errorf("the state should hold the allow_checking the instance held, %q, but holds %q", fmt.Sprintf("%t", upgradeConfigurationHeld.AllowChecking), value)
			}

			return nil
		}),
		resource.TestCheckResourceAttrWith(resourceName, "include_statistics", func(value string) error {
			if value != fmt.Sprintf("%t", upgradeConfigurationHeld.IncludeStatistics) {
				return fmt.Errorf("the state should hold the include_statistics the instance held, %q, but holds %q", fmt.Sprintf("%t", upgradeConfigurationHeld.IncludeStatistics), value)
			}

			return nil
		}),
	)
}

func testAccUpgradeConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_upgrade_configuration" "acceptance" {}
`
}

// testAccUpgradeConfigurationModeOnlyConfig names one of the three settings
// Octopus requires, leaving the other two to be written from the state.
func testAccUpgradeConfigurationModeOnlyConfig(notificationMode string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_upgrade_configuration" "acceptance" {
  notification_mode = %q
}
`, notificationMode)
}

func testAccUpgradeConfigurationConfig(notificationMode string, allowChecking bool, includeStatistics bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_upgrade_configuration" "acceptance" {
  notification_mode  = %q
  allow_checking     = %t
  include_statistics = %t
}
`, notificationMode, allowChecking, includeStatistics)
}
