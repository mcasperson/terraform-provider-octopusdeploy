package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourcePlatformHubCertificates(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	certificateName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha) + " signing"
	resourceName := fmt.Sprintf("octopusdeploy_platform_hub_certificate.%s", localName)
	nameAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_certificates.%s_name", localName)
	partialAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_certificates.%s_partial", localName)
	idsAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_certificates.%s_ids", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the certificate by its exact name, which
			// the provider applies itself because Octopus matches a name as
			// a substring of the name, the subject or the thumbprint.
			{
				Config: testAccPlatformHubCertificateConfig(localName, certificateName, "the signing certificate", testAccPlatformHubCertificatePem, "") +
					testAccDataSourcePlatformHubCertificatesByNameConfig(localName, certificateName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourcePlatformHubCertificatesID(nameAttribute),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_certificates.0.id", resourceName, "id"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_certificates.0.name", resourceName, "name"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_certificates.0.slug", resourceName, "slug"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_certificates.0.thumbprint", resourceName, "thumbprint"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.0.notes", "the signing certificate"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.0.certificate_data_format", "Pem"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.0.has_private_key", "false"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.0.version", "3"),
				),
			},
			// A name that is only part of the name of a certificate matches
			// nothing, because the name is an exact filter.
			{
				Config: testAccPlatformHubCertificateConfig(localName, certificateName, "", testAccPlatformHubCertificatePem, "") +
					testAccDataSourcePlatformHubCertificatesByNameConfig(localName, strings.SplitN(certificateName, " ", 2)[0]),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourcePlatformHubCertificatesID(nameAttribute),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.#", "0"),
				),
			},
			// The partial name is the filter Octopus answers with, so it
			// reaches the certificate through the part of its name.
			{
				Config: testAccPlatformHubCertificateConfig(localName, certificateName, "", testAccPlatformHubCertificatePem, "") +
					testAccDataSourcePlatformHubCertificatesByPartialNameConfig(localName, strings.SplitN(certificateName, " ", 2)[0]) +
					testAccDataSourcePlatformHubCertificatesByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(partialAttribute, "platform_hub_certificates.#", "1"),
					resource.TestCheckResourceAttrPair(partialAttribute, "platform_hub_certificates.0.name", resourceName, "name"),
					resource.TestCheckResourceAttr(idsAttribute, "platform_hub_certificates.#", "1"),
					resource.TestCheckResourceAttrPair(idsAttribute, "platform_hub_certificates.0.id", resourceName, "id"),
				),
			},
			// Octopus reports only the certificates that are not archived
			// unless the archived filter asks for the others, so a new
			// certificate is found once and not found in the archived set.
			{
				Config: testAccPlatformHubCertificateConfig(localName, certificateName, "", testAccPlatformHubCertificatePem, "") +
					testAccDataSourcePlatformHubCertificatesArchivedConfig(localName, certificateName, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.#", "0"),
				),
			},
			{
				Config: testAccPlatformHubCertificateConfig(localName, certificateName, "", testAccPlatformHubCertificatePem, "") +
					testAccDataSourcePlatformHubCertificatesArchivedConfig(localName, certificateName, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_certificates.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_certificates.0.id", resourceName, "id"),
				),
			},
		},
	})
}

func testAccCheckDataSourcePlatformHubCertificatesID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find Platform Hub certificates data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("Platform Hub certificates data source ID not set")
		}

		return nil
	}
}

func testAccDataSourcePlatformHubCertificatesByNameConfig(localName string, name string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_certificates" "%[1]s_name" {
  name       = "%[2]s"
  depends_on = [octopusdeploy_platform_hub_certificate.%[1]s]
}
`, localName, name)
}

func testAccDataSourcePlatformHubCertificatesByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_certificates" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_platform_hub_certificate.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourcePlatformHubCertificatesByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_certificates" "%[1]s_ids" {
  ids        = [octopusdeploy_platform_hub_certificate.%[1]s.id]
  depends_on = [octopusdeploy_platform_hub_certificate.%[1]s]
}
`, localName)
}

func testAccDataSourcePlatformHubCertificatesArchivedConfig(localName string, name string, archived bool) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_certificates" "%[1]s_name" {
  name       = "%[2]s"
  archived   = %[3]t
  depends_on = [octopusdeploy_platform_hub_certificate.%[1]s]
}
`, localName, name, archived)
}
