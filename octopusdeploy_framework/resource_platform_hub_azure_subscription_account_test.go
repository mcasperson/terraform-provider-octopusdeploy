package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Throwaway self-signed certificates generated for these tests, as base64
// encoded PFX files that include the private key and have no password - the
// form Octopus loads a management certificate in. They authorise nothing.
//
//	openssl req -x509 -newkey rsa:2048 -nodes -keyout k.pem -out c.pem -days 3650 -subj "/CN=terraform-provider-octopusdeploy acceptance test"
//	openssl pkcs12 -export -inkey k.pem -in c.pem -passout pass: -out c.pfx
//	base64 -w0 c.pfx
const (
	platformHubAzureSubscriptionTestCertificate           = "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"
	platformHubAzureSubscriptionTestCertificateThumbprint = "63AEEC9CBA0D431223AFFDD153FB23236D2F1ABA"

	platformHubAzureSubscriptionSecondTestCertificate           = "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"
	platformHubAzureSubscriptionSecondTestCertificateThumbprint = "6E807A7F0E545776EC7C6CFCABC931FD7A8CF883"
)

const platformHubAzureSubscriptionTestSubscriptionID = "00000000-0000-0000-0000-000000000001"

func TestAccPlatformHubAzureSubscriptionAccountCreateUpdate(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_subscription_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureSubscriptionAccountConfig(localName, name, "first", platformHubAzureSubscriptionTestCertificate),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAccountExists(resourceName, "AzureSubscription"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttrSet(resourceName, "slug"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", "first"),
					resource.TestCheckResourceAttr(resourceName, "subscription_id", platformHubAzureSubscriptionTestSubscriptionID),
					resource.TestCheckResourceAttr(resourceName, "certificate_thumbprint", platformHubAzureSubscriptionTestCertificateThumbprint),
					resource.TestCheckResourceAttr(resourceName, "azure_environment", ""),
				),
			},
			// Renaming keeps the certificate, and the slug Octopus generated.
			{
				Config: testPlatformHubAzureSubscriptionAccountConfig(localName, updatedName, "second", platformHubAzureSubscriptionTestCertificate),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAccountExists(resourceName, "AzureSubscription"),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", "second"),
					resource.TestCheckResourceAttr(resourceName, "certificate_thumbprint", platformHubAzureSubscriptionTestCertificateThumbprint),
				),
			},
			// A different certificate is sent, and Octopus recomputes the thumbprint.
			{
				Config: testPlatformHubAzureSubscriptionAccountConfig(localName, updatedName, "second", platformHubAzureSubscriptionSecondTestCertificate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "certificate_thumbprint", platformHubAzureSubscriptionSecondTestCertificateThumbprint),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"certificate"},
			},
		},
	})
}

// Without a certificate Octopus generates one when the account is created. An
// update must not replace it, which Octopus does when the certificate is sent
// without a value.
func TestAccPlatformHubAzureSubscriptionAccountGeneratedCertificateIsKept(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_subscription_account." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	var generatedThumbprint string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureSubscriptionAccountWithoutCertificateConfig(localName, name, "first"),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAccountExists(resourceName, "AzureSubscription"),
					resource.TestCheckResourceAttrWith(resourceName, "certificate_thumbprint", func(value string) error {
						if value == "" {
							return fmt.Errorf("expected Octopus to generate a certificate")
						}
						generatedThumbprint = value
						return nil
					}),
				),
			},
			{
				Config: testPlatformHubAzureSubscriptionAccountWithoutCertificateConfig(localName, name, "second"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", "second"),
					resource.TestCheckResourceAttrWith(resourceName, "certificate_thumbprint", func(value string) error {
						if value != generatedThumbprint {
							return fmt.Errorf("the generated certificate was replaced: thumbprint %s became %s", generatedThumbprint, value)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestAccPlatformHubAzureSubscriptionAccountIsolatedEnvironment(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_subscription_account." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_platform_hub_azure_subscription_account" "%s" {
					name                    = "%s"
					subscription_id         = "%s"
					certificate             = "%s"
					azure_environment       = "AzureChinaCloud"
					management_endpoint     = "https://management.core.chinacloudapi.cn/"
					storage_endpoint_suffix = "core.chinacloudapi.cn"
				}`, localName, name, platformHubAzureSubscriptionTestSubscriptionID, platformHubAzureSubscriptionTestCertificate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "azure_environment", "AzureChinaCloud"),
					resource.TestCheckResourceAttr(resourceName, "management_endpoint", "https://management.core.chinacloudapi.cn/"),
					resource.TestCheckResourceAttr(resourceName, "storage_endpoint_suffix", "core.chinacloudapi.cn"),
				),
			},
			// Removing the isolated environment returns the account to the public cloud.
			{
				Config: testPlatformHubAzureSubscriptionAccountConfig(localName, name, "", platformHubAzureSubscriptionTestCertificate),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "azure_environment", ""),
					resource.TestCheckResourceAttr(resourceName, "management_endpoint", ""),
					resource.TestCheckResourceAttr(resourceName, "storage_endpoint_suffix", ""),
				),
			},
		},
	})
}

func TestAccDataSourcePlatformHubAzureSubscriptionAccounts(t *testing.T) {
	token := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	firstName := token + " first"
	secondName := token + " second"
	byName := "data.octopusdeploy_platform_hub_azure_subscription_accounts.by_name"
	byPartialName := "data.octopusdeploy_platform_hub_azure_subscription_accounts.by_partial_name"
	byIDs := "data.octopusdeploy_platform_hub_azure_subscription_accounts.by_ids"

	config := testPlatformHubAzureSubscriptionAccountConfig("first", firstName, "first", platformHubAzureSubscriptionTestCertificate) +
		testPlatformHubAzureSubscriptionAccountConfig("second", secondName, "second", platformHubAzureSubscriptionSecondTestCertificate) +
		fmt.Sprintf(`
data "octopusdeploy_platform_hub_azure_subscription_accounts" "by_name" {
  name       = "%s"
  depends_on = [octopusdeploy_platform_hub_azure_subscription_account.first, octopusdeploy_platform_hub_azure_subscription_account.second]
}

data "octopusdeploy_platform_hub_azure_subscription_accounts" "by_partial_name" {
  partial_name = "%s"
  depends_on   = [octopusdeploy_platform_hub_azure_subscription_account.first, octopusdeploy_platform_hub_azure_subscription_account.second]
}

data "octopusdeploy_platform_hub_azure_subscription_accounts" "by_ids" {
  ids = [octopusdeploy_platform_hub_azure_subscription_account.second.id]
}
`, firstName, token)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byName, "platform_hub_azure_subscription_accounts.#", "1"),
					resource.TestCheckResourceAttrPair(byName, "platform_hub_azure_subscription_accounts.0.id", "octopusdeploy_platform_hub_azure_subscription_account.first", "id"),
					resource.TestCheckResourceAttrPair(byName, "platform_hub_azure_subscription_accounts.0.slug", "octopusdeploy_platform_hub_azure_subscription_account.first", "slug"),
					resource.TestCheckResourceAttr(byName, "platform_hub_azure_subscription_accounts.0.subscription_id", platformHubAzureSubscriptionTestSubscriptionID),
					resource.TestCheckResourceAttr(byName, "platform_hub_azure_subscription_accounts.0.certificate_thumbprint", platformHubAzureSubscriptionTestCertificateThumbprint),
					resource.TestCheckNoResourceAttr(byName, "platform_hub_azure_subscription_accounts.0.certificate"),
					resource.TestCheckResourceAttr(byPartialName, "platform_hub_azure_subscription_accounts.#", "2"),
					resource.TestCheckResourceAttr(byIDs, "platform_hub_azure_subscription_accounts.#", "1"),
					resource.TestCheckResourceAttr(byIDs, "platform_hub_azure_subscription_accounts.0.name", secondName),
				),
			},
		},
	})
}

func testPlatformHubAzureSubscriptionAccountConfig(localName string, name string, description string, certificate string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_azure_subscription_account" "%s" {
  name            = "%s"
  description     = "%s"
  subscription_id = "%s"
  certificate     = "%s"
}
`, localName, name, description, platformHubAzureSubscriptionTestSubscriptionID, certificate)
}

func testPlatformHubAzureSubscriptionAccountWithoutCertificateConfig(localName string, name string, description string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_azure_subscription_account" "%s" {
  name            = "%s"
  description     = "%s"
  subscription_id = "%s"
}
`, localName, name, description, platformHubAzureSubscriptionTestSubscriptionID)
}

// testPlatformHubAccountExists reads the account straight from the Platform Hub
// accounts endpoint and checks its type.
func testPlatformHubAccountExists(resourceName string, accountType string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no Platform Hub account ID is set for %s", resourceName)
		}

		account, err := getPlatformHubAccount[platformHubAccountSummary](octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub account %s: %s", rs.Primary.ID, err)
		}
		if account.AccountType != accountType {
			return fmt.Errorf("Platform Hub account %s is an %s rather than an %s", rs.Primary.ID, account.AccountType, accountType)
		}

		return nil
	}
}

func testPlatformHubAccountCheckDestroy(resourceType string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}

			_, err := getPlatformHubAccount[platformHubAccountSummary](octoClient, rs.Primary.ID)
			if err == nil {
				return fmt.Errorf("Platform Hub account (%s) still exists", rs.Primary.ID)
			}
			if apiError, ok := err.(*core.APIError); !ok || apiError.StatusCode != http.StatusNotFound {
				return fmt.Errorf("unable to confirm Platform Hub account (%s) was deleted: %s", rs.Primary.ID, err)
			}
		}

		return nil
	}
}

func testPlatformHubAzureSubscriptionAccountCheckDestroy(s *terraform.State) error {
	return testPlatformHubAccountCheckDestroy("octopusdeploy_platform_hub_azure_subscription_account")(s)
}
