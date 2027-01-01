package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccOctopusDeployAzureSubscriptionAccountBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_subscription_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	subscriptionID := uuid.New()
	azureEnvironment := "AzureChinaCloud"

	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAzureSubscriptionAccountExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "description", description),
					resource.TestCheckResourceAttr(prefix, "subscription_id", subscriptionID.String()),
					resource.TestCheckResourceAttr(prefix, "azure_environment", azureEnvironment),
					resource.TestCheckResourceAttr(prefix, "management_endpoint", "https://management.core.chinacloudapi.cn/"),
					resource.TestCheckResourceAttr(prefix, "storage_endpoint_suffix", "core.chinacloudapi.cn"),
					resource.TestCheckResourceAttr(prefix, "space_id", space.ID),
					resource.TestCheckResourceAttr(prefix, "tenanted_deployment_participation", string(core.TenantedDeploymentModeUntenanted)),
					resource.TestCheckResourceAttrSet(prefix, "id"),
				),
				Config: testAccAzureSubscriptionAccountBasic(localName, name, description, subscriptionID, azureEnvironment, space.ID),
			},
		},
	})
}

func TestAccOctopusDeployAzureSubscriptionAccountUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_subscription_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	newName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	newDescription := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	subscriptionID := uuid.New()
	azureEnvironment := "AzureChinaCloud"

	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAzureSubscriptionAccountExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "description", description),
					resource.TestCheckResourceAttr(prefix, "subscription_id", subscriptionID.String()),
				),
				Config: testAccAzureSubscriptionAccountBasic(localName, name, description, subscriptionID, azureEnvironment, space.ID),
			},
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAzureSubscriptionAccountExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", newName),
					resource.TestCheckResourceAttr(prefix, "description", newDescription),
					resource.TestCheckResourceAttr(prefix, "subscription_id", subscriptionID.String()),
				),
				Config: testAccAzureSubscriptionAccountBasic(localName, newName, newDescription, subscriptionID, azureEnvironment, space.ID),
			},
		},
	})
}

func TestAccOctopusDeployAzureSubscriptionAccountMinimal(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_subscription_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	subscriptionID := uuid.New()

	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAzureSubscriptionAccountExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "subscription_id", subscriptionID.String()),
					resource.TestCheckResourceAttrSet(prefix, "id"),
				),
				Config: testAccAzureSubscriptionAccountMinimal(localName, name, subscriptionID, space.ID),
			},
		},
	})
}

func TestAccOctopusDeployAzureSubscriptionAccountTenanted(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_subscription_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	subscriptionID := uuid.New()

	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccAzureSubscriptionAccountExists(prefix),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "subscription_id", subscriptionID.String()),
					resource.TestCheckResourceAttr(prefix, "tenanted_deployment_participation", string(core.TenantedDeploymentModeTenantedOrUntenanted)),
				),
				Config: testAccAzureSubscriptionAccountTenanted(localName, name, subscriptionID, space.ID),
			},
		},
	})
}

// TestAccOctopusDeployAzureSubscriptionAccountSubscriptionIDMustBeCanonical: the
// subscription ID travels to Octopus as a GUID, so it always stores the canonical
// lower-case form. A configuration spelled any other way could never reach an empty
// plan, so the value is refused while planning.
func TestAccOctopusDeployAzureSubscriptionAccountSubscriptionIDMustBeCanonical(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_azure_subscription_account" "%s" {
  name            = "%s"
  subscription_id = "ABCDEF01-2345-6789-abcd-ef0123456789"
}
`, localName, name),
				ExpectError: regexp.MustCompile(`(?s)The provided value 'ABCDEF01-2345-6789-abcd-ef0123456789' is stored by\s+Octopus as 'abcdef01-2345-6789-abcd-ef0123456789'`),
			},
		},
	})
}

// TestAccOctopusDeployAzureSubscriptionAccountEnvironmentNeedsBothEndpoints: Octopus
// refuses an account naming an isolated Azure cloud without both endpoint properties,
// "Service Management Endpoint Base URI can't be empty if an isolated Azure Environment
// was selected", which this provider refuses while planning.
func TestAccOctopusDeployAzureSubscriptionAccountEnvironmentNeedsBothEndpoints(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_azure_subscription_account" "%s" {
  name                = "%s"
  subscription_id     = "00000000-0000-0000-0000-000000000000"
  azure_environment   = "AzureChinaCloud"
  management_endpoint = "https://management.core.chinacloudapi.cn/"
}
`, localName, name),
				ExpectError: regexp.MustCompile(`Attribute "storage_endpoint_suffix" must be specified when\s+"azure_environment" is specified`),
			},
		},
	})
}

func TestAccOctopusDeployAzureSubscriptionAccountImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_azure_subscription_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	subscriptionID := uuid.New()
	azureEnvironment := "AzureChinaCloud"

	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccAzureSubscriptionAccountBasic(localName, name, description, subscriptionID, azureEnvironment, space.ID),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"certificate"},
				ImportStateIdFunc:       testAccAzureSubscriptionAccountImportStateIdFunc(resourceName),
			},
		},
	})
}

func testAccAzureSubscriptionAccountBasic(localName, name, description string, subscriptionID uuid.UUID, azureEnvironment, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`resource "octopusdeploy_azure_subscription_account" "%s" {
		name                    = "%s"
		description             = "%s"
		subscription_id         = "%s"
		azure_environment       = "%s"
		management_endpoint     = "https://management.core.chinacloudapi.cn/"
		storage_endpoint_suffix = "core.chinacloudapi.cn"
		space_id                = "%s"
	}`, localName, name, description, subscriptionID.String(), azureEnvironment, spaceID)
}

func testAccAzureSubscriptionAccountMinimal(localName, name string, subscriptionID uuid.UUID, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`resource "octopusdeploy_azure_subscription_account" "%s" {
		name            = "%s"
		subscription_id = "%s"
		space_id        = "%s"
	}`, localName, name, subscriptionID.String(), spaceID)
}

func testAccAzureSubscriptionAccountTenanted(localName, name string, subscriptionID uuid.UUID, spaceID string) string {
	return providerSpaceConfig(spaceID) + fmt.Sprintf(`resource "octopusdeploy_azure_subscription_account" "%s" {
		name                              = "%s"
		subscription_id                   = "%s"
		space_id                          = "%s"
		tenanted_deployment_participation = "%s"
	}`, localName, name, subscriptionID.String(), spaceID, string(core.TenantedDeploymentModeTenantedOrUntenanted))
}

func testAccAzureSubscriptionAccountExists(prefix string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[prefix]
		accountID := rs.Primary.ID
		if _, err := accounts.GetByID(octoClient, rs.Primary.Attributes["space_id"], accountID); err != nil {
			return err
		}

		return nil
	}
}

func testAccAzureSubscriptionAccountCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_azure_subscription_account" {
			continue
		}

		if account, err := accounts.GetByID(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID); err == nil {
			return fmt.Errorf("Azure Subscription account (%s) still exists", account.GetID())
		}
	}

	return nil
}

func testAccAzureSubscriptionAccountImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("Not found: %s", resourceName)
		}

		return rs.Primary.ID, nil
	}
}
