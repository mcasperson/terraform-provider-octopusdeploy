package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func upgradeConfigurationAdversarialConfig(name, mode string, allow, include bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_upgrade_configuration" %q {
  notification_mode  = %q
  allow_checking     = %t
  include_statistics = %t
}
`, name, mode, allow, include)
}

// Any import ID was silently accepted before: Read ignores the ID and
// fetches the singleton, so importing "bogus" adopted the instance's
// configuration and rewrote the ID in state.
func TestAccUpgradeConfigurationAdversarialImportRefusesWrongID(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	for _, id := range []string{"bogus", "Upgrades", "upgrades/extra", "Spaces-1"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig: testAccSnapshotUpgradeConfiguration,
					Config:    testAccUpgradeConfigurationConfig("NeverShow", false, false),
				},
				{
					ResourceName:  "octopusdeploy_upgrade_configuration.acceptance",
					ImportState:   true,
					ImportStateId: id,
					ExpectError:   regexp.MustCompile(`unexpected ID for upgrade configuration`),
				},
			},
		})
	}
}

// Two resources for the one singleton undid each other in every apply,
// without an error, because Octopus replaces the whole configuration.
func TestAccUpgradeConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config: upgradeConfigurationAdversarialConfig("a", "NeverShow", false, false) +
					upgradeConfigurationAdversarialConfig("b", "AlwaysShow", true, true),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`another resource gives .* a different value`),
			},
			// Identical resources agree, so they are allowed.
			{
				Config: upgradeConfigurationAdversarialConfig("a", "NeverShow", false, false) +
					upgradeConfigurationAdversarialConfig("b", "NeverShow", false, false),
				Check: testAccCheckUpgradeConfigurationSettings("NeverShow", false, false),
			},
		},
	})
}

// Octopus parses the mode case-insensitively, trims it, and also accepts
// numeric spellings, answering the canonical spelling for all of them. A
// configuration naming one of those spellings cannot be planned into the
// canonical value (Terraform core rejects a plan differing from a known
// config value), so the provider must refuse it at plan time instead of
// writing it and failing the apply as an inconsistent result.
func TestAccUpgradeConfigurationAdversarialNonCanonicalModeRefused(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	for _, mode := range []string{"alwaysShow", " showonlymajorminor ", "0", "1", "ALWAYSSHOW"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig:   testAccSnapshotUpgradeConfiguration,
					Config:      upgradeConfigurationAdversarialConfig("acceptance", mode, true, false),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`notification_mode`),
				},
			},
		})
	}
}

// A change made in Octopus after the resource was written must show in the
// next plan, not be silently kept: Read reports what the instance holds.
func TestAccUpgradeConfigurationAdversarialOutOfBandChangeShown(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckUpgradeConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationConfig("NeverShow", false, false),
				Check:     testAccCheckUpgradeConfigurationSettings("NeverShow", false, false),
			},
			{
				PreConfig: func() {
					_, err := modifyUpgradeConfiguration(octoClient, &upgradeConfiguration{
						AllowChecking: true, IncludeStatistics: true, NotificationMode: "AlwaysShow",
					})
					require.NoError(t, err)
				},
				Config:             testAccUpgradeConfigurationConfig("NeverShow", false, false),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// Destroy leaves the singleton in Octopus: there is no DELETE, and the
// configuration survives the resource.
func TestAccUpgradeConfigurationAdversarialDestroyLeavesConfiguration(t *testing.T) {
	parallelExclusive(t, "upgrade_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotUpgradeConfiguration,
				Config:    testAccUpgradeConfigurationConfig("ShowOnlyMajorMinor", true, true),
				Check:     testAccCheckUpgradeConfigurationSettings("ShowOnlyMajorMinor", true, true),
			},
			{
				Config:  testAccUpgradeConfigurationConfig("ShowOnlyMajorMinor", true, true),
				Destroy: true,
				Check: func(*terraform.State) error {
					return testAccCheckUpgradeConfigurationSettings("ShowOnlyMajorMinor", true, true)(nil)
				},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			return testAccCheckUpgradeConfigurationRestored(nil)
		},
	})
}
