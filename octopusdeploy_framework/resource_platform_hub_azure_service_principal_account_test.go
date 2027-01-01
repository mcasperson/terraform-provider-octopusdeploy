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
	platformHubAzureServicePrincipalSubscriptionID = "00000000-0000-0000-0000-000000000004"
	platformHubAzureServicePrincipalApplicationID  = "00000000-0000-0000-0000-000000000005"
	platformHubAzureServicePrincipalTenantID       = "00000000-0000-0000-0000-000000000006"
)

func testPlatformHubAzureServicePrincipalAccountBasic(localName string, name string, description string) string {
	return fmt.Sprintf(`resource "octopusdeploy_platform_hub_azure_service_principal_account" "%s" {
		name            = %q
		description     = %q
		subscription_id = %q
		application_id  = %q
		tenant_id       = %q
		password        = "test-password"
	}`, localName, name, description, platformHubAzureServicePrincipalSubscriptionID, platformHubAzureServicePrincipalApplicationID, platformHubAzureServicePrincipalTenantID)
}

func testPlatformHubAzureServicePrincipalAccountExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", resourceName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Platform Hub Azure Service Principal Account ID is set")
		}

		account, err := platformhubaccounts.GetByID(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub Azure Service Principal Account: %s", err)
		}

		if account.GetID() != rs.Primary.ID {
			return fmt.Errorf("Platform Hub Azure Service Principal Account not found")
		}

		return nil
	}
}

func testPlatformHubAzureServicePrincipalAccountCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_platform_hub_azure_service_principal_account" {
			continue
		}

		account, err := platformhubaccounts.GetByID(octoClient, rs.Primary.ID)
		if err == nil && account != nil {
			return fmt.Errorf("Platform Hub Azure Service Principal Account (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}

func TestAccPlatformHubAzureServicePrincipalAccountCreate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_service_principal_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureServicePrincipalAccountBasic(localName, name, description),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureServicePrincipalAccountExists(resourceName),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", description),
					resource.TestCheckResourceAttr(resourceName, "subscription_id", platformHubAzureServicePrincipalSubscriptionID),
					resource.TestCheckResourceAttr(resourceName, "application_id", platformHubAzureServicePrincipalApplicationID),
					resource.TestCheckResourceAttr(resourceName, "tenant_id", platformHubAzureServicePrincipalTenantID),
				),
			},
		},
	})
}

func TestAccPlatformHubAzureServicePrincipalAccountUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_service_principal_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedDescription := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureServicePrincipalAccountBasic(localName, name, description),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureServicePrincipalAccountExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", description),
				),
			},
			{
				Config: testPlatformHubAzureServicePrincipalAccountBasic(localName, updatedName, updatedDescription),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureServicePrincipalAccountExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", updatedDescription),
				),
			},
		},
	})
}

func TestAccPlatformHubAzureServicePrincipalAccountImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_azure_service_principal_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureServicePrincipalAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubAzureServicePrincipalAccountBasic(localName, name, description),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAzureServicePrincipalAccountExists(resourceName),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}
