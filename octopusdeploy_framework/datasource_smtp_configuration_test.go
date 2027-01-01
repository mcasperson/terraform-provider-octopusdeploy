package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The instance holds one SMTP configuration, so the data source reports whatever
// the resource of the same test wrote, and leaves out the password Octopus never
// returns.
func TestAccDataSourceSmtpConfiguration(t *testing.T) {
	parallelExclusive(t, "smtp_configuration")
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_smtp_configuration.acceptance"
	dataSourceName := "data.octopusdeploy_smtp_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSmtpConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com", 587, true, 12000, "octopus", testAccSmtpConfigurationPassword) +
					testAccDataSourceSmtpConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", "smtp"),
					resource.TestCheckResourceAttrPair(dataSourceName, "smtp_host", resourceName, "smtp_host"),
					resource.TestCheckResourceAttrPair(dataSourceName, "smtp_port", resourceName, "smtp_port"),
					resource.TestCheckResourceAttrPair(dataSourceName, "send_email_from", resourceName, "send_email_from"),
					resource.TestCheckResourceAttrPair(dataSourceName, "enable_ssl", resourceName, "enable_ssl"),
					resource.TestCheckResourceAttrPair(dataSourceName, "timeout", resourceName, "timeout"),
					resource.TestCheckResourceAttrPair(dataSourceName, "credentials.credential_type", resourceName, "credentials.credential_type"),
					resource.TestCheckResourceAttrPair(dataSourceName, "credentials.username", resourceName, "credentials.username"),
					// Octopus never returns the password, so neither does the
					// data source.
					resource.TestCheckNoResourceAttr(dataSourceName, "credentials.password"),
				),
			},
			// A configuration without credentials is reported without the
			// credentials object at all.
			{
				Config: testAccSmtpConfigurationWithoutCredentialsConfig(host) +
					testAccDataSourceSmtpConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "smtp_host", host),
					resource.TestCheckNoResourceAttr(dataSourceName, "credentials"),
					resource.TestCheckNoResourceAttr(dataSourceName, "timeout"),
				),
			},
			// The Google credential is reported with both of its attributes,
			// which is what tells the two OAuth types apart.
			{
				Config: testAccSmtpConfigurationGoogleConfig(host) +
					testAccDataSourceSmtpConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "credentials.credential_type", schemas.SmtpCredentialTypeGoogleOAuth),
					resource.TestCheckResourceAttr(dataSourceName, "credentials.google_audience", "https://mail.google.com/"),
					resource.TestCheckResourceAttr(dataSourceName, "credentials.google_service_account", testAccSmtpConfigurationGoogleSA),
				),
			},
		},
	})
}

func testAccDataSourceSmtpConfigurationConfig() string {
	return `
data "octopusdeploy_smtp_configuration" "acceptance" {
  depends_on = [octopusdeploy_smtp_configuration.acceptance]
}
`
}
