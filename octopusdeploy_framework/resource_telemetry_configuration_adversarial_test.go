package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func telemetryConfigurationAdversarialConfig(name string, enabled bool, mode string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_telemetry_configuration" %q {
  enabled = %t
  mode    = %q
}
`, name, enabled, mode)
}

// Any import ID was silently accepted before: Read ignores the ID and
// fetches the singleton, so importing "bogus" adopted the instance's
// configuration and rewrote the ID in state.
func TestAccTelemetryConfigurationAdversarialImportRefusesWrongID(t *testing.T) {
	for _, id := range []string{"bogus", "Telemetry", "telemetry/extra", "Spaces-1"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig: testAccSnapshotTelemetryConfiguration,
					Config:    testAccTelemetryConfigurationConfig(false, "UsageOnly"),
				},
				{
					ResourceName:  "octopusdeploy_telemetry_configuration.acceptance",
					ImportState:   true,
					ImportStateId: id,
					ExpectError:   regexp.MustCompile(`unexpected ID for telemetry configuration`),
				},
			},
		})
	}
}

// Two resources for the one singleton undid each other in every apply,
// without an error, because Octopus replaces the whole configuration.
func TestAccTelemetryConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config: telemetryConfigurationAdversarialConfig("a", false, "UsageOnly") +
					telemetryConfigurationAdversarialConfig("b", true, "All"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`another resource gives .* a different value`),
			},
			// Identical resources agree, so they are allowed.
			{
				Config: telemetryConfigurationAdversarialConfig("a", false, "UsageOnly") +
					telemetryConfigurationAdversarialConfig("b", false, "UsageOnly"),
				Check: testAccCheckTelemetryConfigurationSettings(false, "UsageOnly"),
			},
		},
	})
}

// Octopus parses the mode case-insensitively, accepts numeric spellings,
// and reads a padded or unknown mode as the mode it already holds,
// answering the canonical spelling for all of them. A non-canonical
// spelling cannot be planned into the canonical value (Terraform core
// rejects a plan differing from a known config value), so the provider
// must refuse it at plan time instead of writing it and failing the
// apply as an inconsistent result.
func TestAccTelemetryConfigurationAdversarialNonCanonicalModeRefused(t *testing.T) {
	for _, mode := range []string{"all", "ALL", "usageonly", "0", "1", " All ", "Everything"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig:   testAccSnapshotTelemetryConfiguration,
					Config:      testAccTelemetryConfigurationConfig(true, mode),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`mode.*one of|Attribute mode`),
				},
			},
		})
	}
}

// A change made in Octopus after the resource was written must show in the
// next plan, not be silently kept: Read reports what the instance holds.
func TestAccTelemetryConfigurationAdversarialOutOfBandChangeShown(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckTelemetryConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationConfig(false, "UsageOnly"),
				Check:     testAccCheckTelemetryConfigurationSettings(false, "UsageOnly"),
			},
			{
				PreConfig: func() {
					_, err := modifyTelemetryConfiguration(octoClient, &telemetryConfiguration{Enabled: true, Mode: "All"})
					require.NoError(t, err)
				},
				Config:             testAccTelemetryConfigurationConfig(false, "UsageOnly"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// Destroy leaves the singleton in Octopus: there is no DELETE, and the
// configuration survives the resource.
func TestAccTelemetryConfigurationAdversarialDestroyLeavesConfiguration(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotTelemetryConfiguration,
				Config:    testAccTelemetryConfigurationConfig(false, "UsageOnly"),
				Check:     testAccCheckTelemetryConfigurationSettings(false, "UsageOnly"),
			},
			{
				Config:  testAccTelemetryConfigurationConfig(false, "UsageOnly"),
				Destroy: true,
				Check: func(*terraform.State) error {
					return testAccCheckTelemetryConfigurationSettings(false, "UsageOnly")(nil)
				},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			return testAccCheckTelemetryConfigurationRestored(nil)
		},
	})
}
