package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

func maintenanceConfigurationAdversarialConfig(name string, inMaintenanceMode bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_maintenance_configuration" %q {
  is_in_maintenance_mode = %t
}
`, name, inMaintenanceMode)
}

// Any import ID was silently accepted before: the read ignores the ID and
// fetches the singleton, so importing "bogus" adopted the instance's
// configuration and rewrote the ID in the state.
func TestAccMaintenanceConfigurationAdversarialImportRefusesWrongID(t *testing.T) {
	for _, id := range []string{"bogus", "Maintenance", "maintenance/extra", "Spaces-1"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckMaintenanceConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig: testAccSnapshotMaintenanceConfiguration,
					Config:    testAccMaintenanceConfigurationConfig(true),
				},
				{
					ResourceName:  "octopusdeploy_maintenance_configuration.acceptance",
					ImportState:   true,
					ImportStateId: id,
					ExpectError:   regexp.MustCompile(`unexpected ID for maintenance configuration`),
				},
			},
		})
	}
}

// The import guard refuses before it touches the state, so it is checked
// without an instance as well; the accepted ID is checked by the import step
// of the acceptance test, which needs the schema and a live instance.
func TestMaintenanceConfigurationImportStateRefusesWrongID(t *testing.T) {
	r := &maintenanceConfigurationResource{}

	for _, id := range []string{"bogus", "Maintenance", "upgrades", "", "Spaces-1:maintenance"} {
		resp := &fwresource.ImportStateResponse{}
		r.ImportState(context.Background(), fwresource.ImportStateRequest{ID: id}, resp)
		require.True(t, resp.Diagnostics.HasError(), "import with ID %q should be refused", id)
		require.Equal(t, "unexpected ID for maintenance configuration", resp.Diagnostics.Errors()[0].Summary())
	}
}

// Two resources for the one singleton undid each other in every apply,
// without an error, because Octopus replaces the whole configuration and
// holds no version of it to refuse a stale one.
func TestAccMaintenanceConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	resourceName := "octopusdeploy_maintenance_configuration.a"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotMaintenanceConfiguration,
				Config: maintenanceConfigurationAdversarialConfig("a", true) +
					maintenanceConfigurationAdversarialConfig("b", false),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`another resource gives .* a different value`),
			},
			// Identical resources agree, so they are allowed.
			{
				Config: maintenanceConfigurationAdversarialConfig("a", true) +
					maintenanceConfigurationAdversarialConfig("b", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "is_in_maintenance_mode", "true"),
					testAccCheckMaintenanceConfigurationMode(true),
				),
			},
		},
	})
}

// A change made in Octopus after the resource was written must show in the
// next plan, not be silently kept: the read reports what the instance holds.
func TestAccMaintenanceConfigurationAdversarialOutOfBandChangeShown(t *testing.T) {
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
					resource.TestCheckResourceAttr(resourceName, "is_in_maintenance_mode", "true"),
					testAccCheckMaintenanceConfigurationMode(true),
				),
			},
			{
				PreConfig: func() {
					_, err := modifyMaintenanceConfiguration(octoClient, &maintenanceConfiguration{IsInMaintenanceMode: false})
					require.NoError(t, err)
				},
				Config:             testAccMaintenanceConfigurationConfig(true),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// A configuration naming no mode, created on an instance already in
// maintenance mode, is written the mode the instance holds rather than the
// mode an unset attribute settles on: adopting it must not take the
// instance out of maintenance mode, which is the opposite of what the
// attribute promises.
func TestAccMaintenanceConfigurationAdversarialCreateWhileInMaintenanceModeKeepsTheMode(t *testing.T) {
	resourceName := "octopusdeploy_maintenance_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckMaintenanceConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccSnapshotMaintenanceConfiguration()
					_, err := modifyMaintenanceConfiguration(octoClient, &maintenanceConfiguration{IsInMaintenanceMode: true})
					require.NoError(t, err)
				},
				Config: testAccMaintenanceConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "is_in_maintenance_mode", "true"),
					testAccCheckMaintenanceConfigurationMode(true),
				),
			},
		},
	})
}
