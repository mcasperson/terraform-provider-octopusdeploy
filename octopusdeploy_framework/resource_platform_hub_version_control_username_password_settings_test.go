package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testPlatformHubVersionControlSettingsExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		_, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", resourceName)
		}
		return nil
	}
}

func TestAccPlatformHubVersionControlUsernamePasswordSettingsBasic(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	resourceName := "octopusdeploy_platform_hub_version_control_username_password_settings.test"

	url := "https://github.com/acme/hello-world.git"
	username := "test-user"
	password := "test-password"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubVersionControlUsernamePasswordSettings(url, "main", ".octopus", username, password, false, ""),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubVersionControlSettingsExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.PlatformHubVersionControlSettingsID),
					resource.TestCheckResourceAttr(resourceName, "url", url),
					resource.TestCheckResourceAttr(resourceName, "default_branch", "main"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus"),
					resource.TestCheckResourceAttr(resourceName, "username", username),
					resource.TestCheckResourceAttr(resourceName, "password", password),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "false"),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "0"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeUsernamePassword, "", false, 0),
				),
			},
			{
				Config: testPlatformHubVersionControlUsernamePasswordSettings(url, "develop", ".octopus/updated", username, password, true, `["release/*", "hotfix/*"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "default_branch", "develop"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus/updated"),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "true"),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protected_branch_name_patterns.*", "release/*"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protected_branch_name_patterns.*", "hotfix/*"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeUsernamePassword, "", true, 2),
				),
			},
			// Import keeps the protected settings; the password is null until one apply
			// writes it back, so do not verify against the configuration yet.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.PlatformHubVersionControlSettingsID,
				ImportStateVerify: false,
			},
			{
				Config: testPlatformHubVersionControlUsernamePasswordSettings(url, "develop", ".octopus/updated", username, password, true, `["release/*", "hotfix/*"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "password", password),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeUsernamePassword, "", true, 2),
				),
			},
			// Hand the singleton back to anonymous settings.
			{
				Config: `
resource "octopusdeploy_platform_hub_version_control_anonymous_settings" "test" {
  url            = "` + url + `"
  default_branch = "main"
  base_path      = ".octopus"
}`,
				Check: testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", false, 0),
			},
		},
	})
}

func testPlatformHubVersionControlUsernamePasswordSettings(url, defaultBranch, basePath, username, password string, protectedDefaultBranch bool, protectedPatterns string) string {
	patterns := ""
	if protectedPatterns != "" {
		patterns = "\n  protected_branch_name_patterns = " + protectedPatterns
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_username_password_settings" "test" {
  url                      = "%s"
  default_branch           = "%s"
  base_path                = "%s"
  username                 = "%s"
  password                 = "%s"
  protected_default_branch = %t%s
}`, url, defaultBranch, basePath, username, password, protectedDefaultBranch, patterns)
}
