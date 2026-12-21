package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// maintenanceConfigurationHeld holds what the instance reported before the tests
// of this resource wrote to it. The instance has one maintenance configuration
// and every space shares it, so these tests put it back the way they found it,
// which they can do because Octopus reads nothing besides the mode of a write.
var maintenanceConfigurationHeld *maintenanceConfiguration

// The instance holds one maintenance configuration, so these tests write it,
// change it and put it back at the end of each one.
func TestAccMaintenanceConfiguration(t *testing.T) {
	resourceName := "octopusdeploy_maintenance_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotMaintenanceConfiguration,
				Config:    testAccMaintenanceConfigurationConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMaintenanceConfigurationMode(true),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.MaintenanceConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "is_in_maintenance_mode", "true"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.MaintenanceConfigurationID,
				ImportStateVerify: true,
			},
			// Taking the instance out of maintenance mode is written the same way
			// as putting it into one, because Octopus requires the mode of every
			// request it accepts and the route the write is made on stays open
			// while the instance is in maintenance mode.
			{
				Config: testAccMaintenanceConfigurationConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMaintenanceConfigurationMode(false),
					resource.TestCheckResourceAttr(resourceName, "is_in_maintenance_mode", "false"),
				),
			},
		},
	})
}

// A configuration of this type names no setting at all and is still written the
// mode Octopus requires of it, so what such a configuration holds is the mode the
// instance already held rather than the mode an unset attribute settles on.
func TestAccMaintenanceConfigurationKeepsWhatTheInstanceHolds(t *testing.T) {
	resourceName := "octopusdeploy_maintenance_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotMaintenanceConfiguration,
				Config:    testAccMaintenanceConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMaintenanceConfigurationUnchanged(),
					testAccCheckMaintenanceConfigurationAsHeld(resourceName),
				),
			},
			// A configuration that stops naming the mode it wrote keeps that mode
			// rather than settling on a mode of the provider's own.
			{
				Config: testAccMaintenanceConfigurationConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMaintenanceConfigurationMode(true),
				),
			},
			{
				Config: testAccMaintenanceConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckMaintenanceConfigurationMode(true),
					resource.TestCheckResourceAttr(resourceName, "is_in_maintenance_mode", "true"),
				),
			},
		},
	})
}

// Destroying a configuration of this type leaves the instance in whatever mode
// was last written to it, which is what an instance put into maintenance mode and
// then destroyed out of a configuration of this type is left as: the mode is still
// on it, and only the tests of this resource put it back.
func TestAccMaintenanceConfigurationDestroyLeavesTheModeAlone(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationLeftInMaintenanceMode,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotMaintenanceConfiguration,
				Config:    testAccMaintenanceConfigurationConfig(true),
				Check:     testAccCheckMaintenanceConfigurationMode(true),
			},
		},
	})
}

func TestMaintenanceConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/maintenanceconfiguration", maintenanceConfigurationPath())
}

func TestMaintenanceConfigurationRequest(t *testing.T) {
	// The mode is the only setting Octopus reads of a request, and there is no ID
	// among the settings it reads because Octopus reports the fixed ID of its
	// singleton whatever it is given.
	request := maintenanceConfigurationRequest(&schemas.MaintenanceConfigurationResourceModel{
		IsInMaintenanceMode: types.BoolValue(true),
	})

	require.True(t, request.IsInMaintenanceMode)
}

func TestMaintenanceConfigurationRequestOfAnUnsetMode(t *testing.T) {
	// An attribute holding nothing at all is written as no maintenance mode, which
	// is why a plan holding nothing is completed from the instance before it is
	// written rather than sent as it stands.
	request := maintenanceConfigurationRequest(&schemas.MaintenanceConfigurationResourceModel{})

	require.False(t, request.IsInMaintenanceMode)
}

func TestFlattenMaintenanceConfiguration(t *testing.T) {
	model := schemas.MaintenanceConfigurationResourceModel{}

	flattenMaintenanceConfiguration(&maintenanceConfiguration{
		ID:                  "maintenance",
		IsInMaintenanceMode: true,
	}, &model)

	require.Equal(t, schemas.MaintenanceConfigurationID, model.ID.ValueString())
	require.True(t, model.IsInMaintenanceMode.ValueBool())
}

func TestFlattenMaintenanceConfigurationDataSource(t *testing.T) {
	data := flattenMaintenanceConfigurationDataSource(&maintenanceConfiguration{
		ID:                  "maintenance",
		IsInMaintenanceMode: true,
	})

	require.Equal(t, schemas.MaintenanceConfigurationID, data.ID.ValueString())
	require.True(t, data.IsInMaintenanceMode.ValueBool())
}

func TestMaintenanceConfigurationID(t *testing.T) {
	// The ID Octopus reports of the maintenance configuration of an instance is
	// the fixed ID its singleton carries, which is what this resource gives the
	// document in every state it holds.
	require.Equal(t, "maintenance", schemas.MaintenanceConfigurationID)
}

// testAccSnapshotMaintenanceConfiguration remembers what the instance holds
// before a test writes to it, because the instance holds one maintenance
// configuration for every space it has, and leaving that mode on an instance
// refuses changes from everyone who cannot administer it.
//
// The first capture is the one kept: a step of this kind is configured more than
// once by the harness, once to apply what the test writes and again to plan it,
// so a capture taken unconditionally would remember the mode the test itself just
// wrote and the check that restores the instance would then be comparing the
// instance with that instead of with the mode it was found holding.
func testAccSnapshotMaintenanceConfiguration() {
	if octoClient == nil {
		return
	}

	if maintenanceConfigurationHeld != nil {
		return
	}

	configuration, err := getMaintenanceConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the maintenance configuration before changing it: %s", err))
	}

	maintenanceConfigurationHeld = configuration
}

// testAccCheckMaintenanceConfigurationRestored puts the maintenance configuration
// of the instance back as it was found, and fails when that did not take.
func testAccCheckMaintenanceConfigurationRestored(_ *terraform.State) error {
	if maintenanceConfigurationHeld == nil {
		return fmt.Errorf("the maintenance configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifyMaintenanceConfiguration(octoClient, maintenanceConfigurationHeld); err != nil {
		return fmt.Errorf("error restoring the maintenance configuration: %s", err)
	}

	configuration, err := getMaintenanceConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving maintenance configuration: %s", err)
	}

	if configuration.IsInMaintenanceMode != maintenanceConfigurationHeld.IsInMaintenanceMode {
		return fmt.Errorf("the maintenance configuration was not restored: it should hold maintenance mode %t but holds %t",
			maintenanceConfigurationHeld.IsInMaintenanceMode, configuration.IsInMaintenanceMode)
	}

	return nil
}

// testAccCheckMaintenanceConfigurationLeftInMaintenanceMode asks the instance at
// the end of a test whether destroying the configuration that put it into
// maintenance mode left it there, which is what a resource with nothing to delete
// leaves behind. The mode is put back by the check that restores it, which runs
// after this one.
func testAccCheckMaintenanceConfigurationLeftInMaintenanceMode(_ *terraform.State) error {
	configuration, err := getMaintenanceConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving maintenance configuration: %s", err)
	}

	if !configuration.IsInMaintenanceMode {
		return fmt.Errorf("destroying a maintenance configuration leaves the instance in the mode it was left in, but the instance is not in maintenance mode")
	}

	if _, err := modifyMaintenanceConfiguration(octoClient, &maintenanceConfiguration{IsInMaintenanceMode: false}); err != nil {
		return fmt.Errorf("error taking the instance out of maintenance mode: %s", err)
	}

	return nil
}

// testAccCheckMaintenanceConfigurationUnchanged asks the instance whether it still
// holds the mode it was captured as holding before a test wrote to it.
func testAccCheckMaintenanceConfigurationUnchanged() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if maintenanceConfigurationHeld == nil {
			return fmt.Errorf("the maintenance configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getMaintenanceConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving maintenance configuration: %s", err)
		}

		if configuration.IsInMaintenanceMode != maintenanceConfigurationHeld.IsInMaintenanceMode {
			return fmt.Errorf("the maintenance configuration should not have changed: it should hold maintenance mode %t but holds %t",
				maintenanceConfigurationHeld.IsInMaintenanceMode, configuration.IsInMaintenanceMode)
		}

		return nil
	}
}

// testAccCheckMaintenanceConfigurationMode asks the instance which maintenance
// mode it holds.
func testAccCheckMaintenanceConfigurationMode(inMaintenanceMode bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getMaintenanceConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving maintenance configuration: %s", err)
		}

		if configuration.IsInMaintenanceMode != inMaintenanceMode {
			return fmt.Errorf("the maintenance configuration should hold maintenance mode %t, but holds %t", inMaintenanceMode, configuration.IsInMaintenanceMode)
		}

		return nil
	}
}

// testAccCheckMaintenanceConfigurationAsHeld asks the state to hold the mode the
// instance was holding before anything was written to it, which is what a
// configuration naming no mode of its own is written back.
func testAccCheckMaintenanceConfigurationAsHeld(resourceName string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(resourceName, "is_in_maintenance_mode", func(value string) error {
		held := fmt.Sprintf("%t", maintenanceConfigurationHeld.IsInMaintenanceMode)
		if value != held {
			return fmt.Errorf("the state should hold the maintenance mode the instance held, %q, but holds %q", held, value)
		}

		return nil
	})
}

func testAccMaintenanceConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_maintenance_configuration" "acceptance" {}
`
}

func testAccMaintenanceConfigurationConfig(inMaintenanceMode bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_maintenance_configuration" "acceptance" {
  is_in_maintenance_mode = %t
}
`, inMaintenanceMode)
}
