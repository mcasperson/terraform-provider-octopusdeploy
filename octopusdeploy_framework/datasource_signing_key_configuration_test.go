package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The data source reports the one signing key configuration the instance holds,
// which is the rotation policy it was installed with however it came by it, so
// what it reports of a configuration this resource wrote is what the instance
// now holds for it.
func TestAccSigningKeyConfigurationDataSource(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	dataSourceName := "data.octopusdeploy_signing_key_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationConfig(120, 60, "External") + testAccSigningKeyConfigurationDependentDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(120, 60),
					testAccCheckSigningKeyConfigurationHostingLocation("External"),
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.SigningKeyConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "expire_after_days", "120"),
					resource.TestCheckResourceAttr(dataSourceName, "revoke_after_days", "60"),
					resource.TestCheckResourceAttr(dataSourceName, "public_key_hosting_location", "External"),
				),
			},
		},
	})
}

// A data source asked for on its own reports the configuration of the instance
// as it stands, which is what an instance no configuration of this type has ever
// been written for holds.
func TestAccSigningKeyConfigurationDataSourceAlone(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	dataSourceName := "data.octopusdeploy_signing_key_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.SigningKeyConfigurationID),
					resource.TestCheckResourceAttrWith(dataSourceName, "expire_after_days", func(value string) error {
						return testAccCompareSigningKeyConfigurationInt("expire_after_days", signingKeyConfigurationHeld.ExpireAfterDays, value)
					}),
					resource.TestCheckResourceAttrWith(dataSourceName, "revoke_after_days", func(value string) error {
						return testAccCompareSigningKeyConfigurationInt("revoke_after_days", signingKeyConfigurationHeld.RevokeAfterDays, value)
					}),
					resource.TestCheckResourceAttrWith(dataSourceName, "public_key_hosting_location", func(value string) error {
						if value != signingKeyConfigurationHeld.PublicKeyHostingLocation {
							return fmt.Errorf("the data source should report the hosting location the instance holds, %q, but reports %q", signingKeyConfigurationHeld.PublicKeyHostingLocation, value)
						}

						return nil
					}),
				),
			},
		},
	})
}

func testAccSigningKeyConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_signing_key_configuration" "acceptance" {}
`
}

// A data source of the same singleton written by a resource has to be told to
// read it afterwards, because Terraform reads a data source it is not told
// otherwise to wait for before anything is written to the instance.
func testAccSigningKeyConfigurationDependentDataSourceConfig() string {
	return `
data "octopusdeploy_signing_key_configuration" "acceptance" {
  depends_on = [octopusdeploy_signing_key_configuration.acceptance]
}
`
}
