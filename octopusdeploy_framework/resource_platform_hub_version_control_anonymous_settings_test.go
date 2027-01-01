package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccPlatformHubVersionControlAnonymousSettingsBasic(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	resourceName := "octopusdeploy_platform_hub_version_control_anonymous_settings.test"
	dataSourceName := "data.octopusdeploy_platform_hub_version_control_settings.test"
	url := "https://github.com/acme/hello-world.git"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubVersionControlAnonymousSettings(url, "main", ".octopus", false, ""),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubVersionControlSettingsExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.PlatformHubVersionControlSettingsID),
					resource.TestCheckResourceAttr(resourceName, "url", url),
					resource.TestCheckResourceAttr(resourceName, "default_branch", "main"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus"),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "false"),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "0"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", false, 0),
				),
			},
			{
				Config: testPlatformHubVersionControlAnonymousSettings(url, "develop", ".octopus/updated", true, `["release/*", "hotfix/*"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "default_branch", "develop"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus/updated"),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "true"),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protected_branch_name_patterns.*", "release/*"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protected_branch_name_patterns.*", "hotfix/*"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", true, 2),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.PlatformHubVersionControlSettingsID,
				ImportStateVerify: true,
			},
			{
				Config: testPlatformHubVersionControlAnonymousSettings(url, "develop", ".octopus/updated", true, `["release/*", "hotfix/*"]`) +
					testAccPlatformHubVersionControlSettingsDataSource(resourceName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.PlatformHubVersionControlSettingsID),
					resource.TestCheckResourceAttr(dataSourceName, "url", url),
					resource.TestCheckResourceAttr(dataSourceName, "default_branch", "develop"),
					resource.TestCheckResourceAttr(dataSourceName, "base_path", ".octopus/updated"),
					resource.TestCheckResourceAttr(dataSourceName, "protected_default_branch", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "protected_branch_name_patterns.#", "2"),
					resource.TestCheckResourceAttr(dataSourceName, "credential_type", platformHubVersionControlCredentialTypeAnonymous),
					resource.TestCheckNoResourceAttr(dataSourceName, "git_credential_id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "github_connection_id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "username"),
				),
			},
		},
	})
}

func testPlatformHubVersionControlAnonymousSettings(url, defaultBranch, basePath string, protectedDefaultBranch bool, protectedPatterns string) string {
	patterns := ""
	if protectedPatterns != "" {
		patterns = "\n  protected_branch_name_patterns = " + protectedPatterns
	}
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_anonymous_settings" "test" {
  url                      = "%s"
  default_branch           = "%s"
  base_path                = "%s"
  protected_default_branch = %t%s
}`, url, defaultBranch, basePath, protectedDefaultBranch, patterns)
}
