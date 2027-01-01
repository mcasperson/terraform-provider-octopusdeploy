package octopusdeploy_framework

import (
	"fmt"
	"os"
	"testing"

	internaltest "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/test"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// platformHubGitHubConnectionIDVariable names an existing Platform Hub GitHub App connection. The
// provider cannot create one - a connection exists only after the Octopus GitHub App has been
// installed and connected in Platform Hub - so the test runs only when it is supplied.
const platformHubGitHubConnectionIDVariable = "OCTOPUS_PLATFORM_HUB_GITHUB_CONNECTION_ID"

// TestAccPlatformHubVersionControlGitHubSettingsBasic writes the Platform Hub version control
// settings with a GitHub App connection, changes them, imports them, and reads them through the data
// source. It does not call t.Parallel(): every Platform Hub version control test writes the same
// server singleton.
func TestAccPlatformHubVersionControlGitHubSettingsBasic(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	connectionID := os.Getenv(platformHubGitHubConnectionIDVariable)
	internaltest.SkipWithout(t, internaltest.ServiceGitHubApp, connectionID != "",
		platformHubGitHubConnectionIDVariable+" is not set; a Platform Hub GitHub App connection cannot be created by the provider")

	resourceName := "octopusdeploy_platform_hub_version_control_github_settings.test"
	dataSourceName := "data.octopusdeploy_platform_hub_version_control_settings.test"
	url := "https://github.com/acme/hello-world.git"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubVersionControlGitHubSettings(connectionID, url, "main", ".octopus", false),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubVersionControlSettingsExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.PlatformHubVersionControlSettingsID),
					resource.TestCheckResourceAttr(resourceName, "url", url),
					resource.TestCheckResourceAttr(resourceName, "github_connection_id", connectionID),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "0"),
					testAccCheckPlatformHubVersionControlGitHubConnectionOnServer(connectionID),
				),
			},
			{
				Config: testAccPlatformHubVersionControlGitHubSettings(connectionID, url, "develop", ".octopus/updated", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "default_branch", "develop"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus/updated"),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "true"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeGitHub, "", true, 0),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.PlatformHubVersionControlSettingsID,
				ImportStateVerify: true,
			},
			{
				Config: testAccPlatformHubVersionControlGitHubSettings(connectionID, url, "develop", ".octopus/updated", true) +
					testAccPlatformHubVersionControlSettingsDataSource(resourceName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "credential_type", platformHubVersionControlCredentialTypeGitHub),
					resource.TestCheckResourceAttr(dataSourceName, "github_connection_id", connectionID),
					resource.TestCheckNoResourceAttr(dataSourceName, "git_credential_id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "username"),
				),
			},
		},
	})
}

func testAccPlatformHubVersionControlGitHubSettings(connectionID, url, defaultBranch, basePath string, protectedDefaultBranch bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_github_settings" "test" {
  url                      = "%s"
  default_branch           = "%s"
  base_path                = "%s"
  github_connection_id     = "%s"
  protected_default_branch = %t
}
`, url, defaultBranch, basePath, connectionID, protectedDefaultBranch)
}

func testAccCheckPlatformHubVersionControlGitHubConnectionOnServer(connectionID string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		settings, err := getPlatformHubVersionControlSettings(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving platform hub version control settings: %s", err)
		}
		if settings.Credentials.Type != platformHubVersionControlCredentialTypeGitHub || settings.Credentials.ID != connectionID {
			return fmt.Errorf("the server holds %q credentials with id %q, expected GitHub connection %q", settings.Credentials.Type, settings.Credentials.ID, connectionID)
		}
		return nil
	}
}
