package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func testAccSigningKeyConfigurationPartialConfig(expireAfterDays int) string {
	return fmt.Sprintf(`
resource "octopusdeploy_signing_key_configuration" "acceptance" {
  expire_after_days = %d
}
`, expireAfterDays)
}

func testAccSigningKeyConfigurationDualConfig(name string, expireAfterDays, revokeAfterDays int, hostingLocation string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_signing_key_configuration" %q {
  expire_after_days           = %d
  revoke_after_days           = %d
  public_key_hosting_location = %q
}
`, name, expireAfterDays, revokeAfterDays, hostingLocation)
}

// Any import ID was silently accepted before: Read ignores the ID and
// fetches the singleton, so importing "bogus" adopted the instance's
// configuration and rewrote the ID in state.
func TestAccSigningKeyConfigurationAdversarialImportRefusesWrongID(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	for _, id := range []string{"bogus", "Signing-Key", "signing-key/extra", "Spaces-1"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig:   testAccSnapshotSigningKeyConfiguration,
					Config:      testAccSigningKeyConfigurationConfig(30, 45, "Internal"),
					ImportState: false,
				},
				{
					ResourceName:  "octopusdeploy_signing_key_configuration.acceptance",
					ImportState:   true,
					ImportStateId: id,
					ExpectError:   regexp.MustCompile(`unexpected ID for signing key configuration`),
				},
			},
		})
	}
}

// Two resources for the one singleton undid each other in every apply,
// without an error, because Octopus replaces the whole configuration.
func TestAccSigningKeyConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config: testAccSigningKeyConfigurationDualConfig("a", 30, 45, "Internal") +
					testAccSigningKeyConfigurationDualConfig("b", 60, 45, "Internal"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`another resource gives .* a different value`),
			},
			// Identical resources agree, so they are allowed.
			{
				Config: testAccSigningKeyConfigurationDualConfig("a", 30, 45, "Internal") +
					testAccSigningKeyConfigurationDualConfig("b", 30, 45, "Internal"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(30, 45),
					testAccCheckSigningKeyConfigurationHostingLocation("Internal"),
				),
			},
		},
	})
}

// An update naming only one attribute keeps the others the instance
// already holds, rather than writing 0 or settling on Internal.
func TestAccSigningKeyConfigurationAdversarialPartialUpdateKeepsOthers(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationConfig(30, 45, "External"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(30, 45),
					testAccCheckSigningKeyConfigurationHostingLocation("External"),
				),
			},
			{
				Config: testAccSigningKeyConfigurationPartialConfig(60),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(60, 45),
					testAccCheckSigningKeyConfigurationHostingLocation("External"),
					resource.TestCheckResourceAttr("octopusdeploy_signing_key_configuration.acceptance", "expire_after_days", "60"),
					resource.TestCheckResourceAttr("octopusdeploy_signing_key_configuration.acceptance", "revoke_after_days", "45"),
					resource.TestCheckResourceAttr("octopusdeploy_signing_key_configuration.acceptance", "public_key_hosting_location", "External"),
				),
			},
		},
	})
}

// Octopus canonicalises the hosting location, so a non-canonical spelling
// can never match the state it answers; refuse it at plan time.
func TestAccSigningKeyConfigurationAdversarialNonCanonicalHostingLocationRefused(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	for _, location := range []string{"internal", "INTERNAL", "external", " Internal ", "Everywhere"} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
			Steps: []resource.TestStep{
				{
					PreConfig:   testAccSnapshotSigningKeyConfiguration,
					Config:      testAccSigningKeyConfigurationConfig(90, 90, location),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`public_key_hosting_location.*one of|Attribute public_key_hosting_location`),
				},
			},
		})
	}
}

// A change made in Octopus after the resource was written must show in
// the next plan, not be silently kept: Read reports what the instance holds.
func TestAccSigningKeyConfigurationAdversarialOutOfBandChangeShown(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationConfig(30, 45, "Internal"),
				Check:     testAccCheckSigningKeyConfigurationDays(30, 45),
			},
			{
				PreConfig: func() {
					_, err := modifySigningKeyConfiguration(octoClient, &signingKeyConfiguration{ExpireAfterDays: 120, RevokeAfterDays: 60, PublicKeyHostingLocation: "External"})
					require.NoError(t, err)
				},
				Config:             testAccSigningKeyConfigurationConfig(30, 45, "Internal"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// Destroy leaves the singleton in Octopus: there is no DELETE, and the
// configuration survives the resource.
func TestAccSigningKeyConfigurationAdversarialDestroyLeavesConfiguration(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationConfig(30, 45, "Internal"),
				Check:     testAccCheckSigningKeyConfigurationDays(30, 45),
			},
			{
				Config:  testAccSigningKeyConfigurationConfig(30, 45, "Internal"),
				Destroy: true,
				Check: func(*terraform.State) error {
					return testAccCheckSigningKeyConfigurationDays(30, 45)(nil)
				},
			},
		},
		CheckDestroy: testAccCheckSigningKeyConfigurationRestored,
	})
}
