package octopusdeploy_framework

import (
	"fmt"
	"slices"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccPlatformHubGenericOidcAccountCreate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_generic_oidc_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	audience := "api://default"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubGenericOidcAccountBasic(localName, name, description, audience),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubGenericOidcAccountExists(resourceName, "space", "project"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", description),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "audience", audience),
				),
			},
		},
	})
}

func TestAccPlatformHubGenericOidcAccountUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_generic_oidc_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	audience := "api://default"

	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedDescription := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedAudience := "api://updated"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubGenericOidcAccountBasic(localName, name, description, audience),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubGenericOidcAccountExists(resourceName, "space", "project"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", description),
					resource.TestCheckResourceAttr(resourceName, "audience", audience),
				),
			},
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_platform_hub_generic_oidc_account" "%s" {
					name                   = "%s"
					description            = "%s"
					execution_subject_keys = ["space", "environment", "project"]
					audience               = "%s"
				}`, localName, updatedName, updatedDescription, updatedAudience),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubGenericOidcAccountExists(resourceName, "space", "environment", "project"),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", updatedDescription),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "audience", updatedAudience),
				),
			},
		},
	})
}

func TestAccPlatformHubGenericOidcAccountImport(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_generic_oidc_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	audience := "api://default"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGenericOidcAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubGenericOidcAccountBasic(localName, name, description, audience),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubGenericOidcAccountExists(resourceName, "space", "project"),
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

func testPlatformHubGenericOidcAccountBasic(localName string, name string, description string, audience string) string {
	return fmt.Sprintf(`resource "octopusdeploy_platform_hub_generic_oidc_account" "%s" {
		name                   = "%s"
		description            = "%s"
		execution_subject_keys = ["space", "project"]
		audience               = "%s"
	}`, localName, name, description, audience)
}

func testPlatformHubGenericOidcAccountExists(resourceName string, expectedSubjectKeys ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", resourceName)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Platform Hub Generic OIDC Account ID is set")
		}

		account, err := getPlatformHubAccount[platformHubGenericOidcAccount](octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub Generic OIDC Account: %s", err)
		}

		if account.ID != rs.Primary.ID {
			return fmt.Errorf("Platform Hub Generic OIDC Account not found")
		}
		if account.AccountType != schemas.PlatformHubGenericOidcAccountType {
			return fmt.Errorf("Platform Hub Generic OIDC Account has account type %s", account.AccountType)
		}
		if len(account.ExecutionSubjectKeys) != len(expectedSubjectKeys) {
			return fmt.Errorf("Platform Hub Generic OIDC Account has execution subject keys %v, expected %v", account.ExecutionSubjectKeys, expectedSubjectKeys)
		}
		for _, expected := range expectedSubjectKeys {
			if !slices.Contains(account.ExecutionSubjectKeys, expected) {
				return fmt.Errorf("Platform Hub Generic OIDC Account is missing execution subject key %s", expected)
			}
		}

		return nil
	}
}

func testPlatformHubGenericOidcAccountCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_platform_hub_generic_oidc_account" {
			continue
		}

		account, err := getPlatformHubAccount[platformHubGenericOidcAccount](octoClient, rs.Primary.ID)
		if err == nil && account != nil {
			return fmt.Errorf("Platform Hub Generic OIDC Account (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}
