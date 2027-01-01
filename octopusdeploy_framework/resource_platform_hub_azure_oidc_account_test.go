package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	platformHubAzureOidcSubscriptionID = "00000000-0000-0000-0000-000000000001"
	platformHubAzureOidcApplicationID  = "00000000-0000-0000-0000-000000000002"
	platformHubAzureOidcTenantID       = "00000000-0000-0000-0000-000000000003"
)

func testPlatformHubAzureOidcAccountBasic(localName string, name string, description string) string {
	return fmt.Sprintf(`resource "octopusdeploy_platform_hub_azure_oidc_account" "%s" {
		name            = %q
		description     = %q
		subscription_id = %q
		application_id  = %q
		tenant_id       = %q
		audience        = "api://AzureADTokenExchange"
		execution_subject_keys    = ["space", "project"]
		health_subject_keys       = ["space", "target"]
		account_test_subject_keys = ["space"]
	}`, localName, name, description, platformHubAzureOidcSubscriptionID, platformHubAzureOidcApplicationID, platformHubAzureOidcTenantID)
}

func testPlatformHubAzureOidcAccountExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", resourceName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Platform Hub Azure OIDC Account ID is set")
		}

		account, err := platformhubaccounts.GetByID(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub Azure OIDC Account: %s", err)
		}

		if account.GetID() != rs.Primary.ID {
			return fmt.Errorf("Platform Hub Azure OIDC Account not found")
		}

		return nil
	}
}

func testPlatformHubAzureOidcAccountCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_platform_hub_azure_oidc_account" {
			continue
		}

		account, err := platformhubaccounts.GetByID(octoClient, rs.Primary.ID)
		if err == nil && account != nil {
			return fmt.Errorf("Platform Hub Azure OIDC Account (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}

func TestAccPlatformHubAzureOidcAccountCreate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_oidc_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureOidcAccountBasic(localName, name, description),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureOidcAccountExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", description),
					resource.TestCheckResourceAttr(resourceName, "subscription_id", platformHubAzureOidcSubscriptionID),
					resource.TestCheckResourceAttr(resourceName, "application_id", platformHubAzureOidcApplicationID),
					resource.TestCheckResourceAttr(resourceName, "tenant_id", platformHubAzureOidcTenantID),
					resource.TestCheckResourceAttr(resourceName, "audience", "api://AzureADTokenExchange"),
					resource.TestCheckTypeSetElemAttr(resourceName, "execution_subject_keys.*", "space"),
					resource.TestCheckTypeSetElemAttr(resourceName, "health_subject_keys.*", "target"),
					resource.TestCheckTypeSetElemAttr(resourceName, "account_test_subject_keys.*", "space"),
				),
			},
		},
	})
}

func TestAccPlatformHubAzureOidcAccountUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_oidc_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedDescription := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureOidcAccountBasic(localName, name, description),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureOidcAccountExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", description),
				),
			},
			{
				Config: testPlatformHubAzureOidcAccountBasic(localName, updatedName, updatedDescription),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureOidcAccountExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", updatedDescription),
				),
			},
		},
	})
}

func TestAccPlatformHubAzureOidcAccountImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_oidc_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureOidcAccountBasic(localName, name, description),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureOidcAccountExists(resourceName),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
