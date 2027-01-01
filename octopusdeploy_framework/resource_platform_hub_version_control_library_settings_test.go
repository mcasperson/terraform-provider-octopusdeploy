package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccPlatformHubVersionControlLibrarySettingsBasic points the Platform Hub version control
// settings at a Platform Hub Git credential, changes them, imports them, reads them through the
// data source, and finally hands the singleton back to anonymous settings so the credential is no
// longer referenced when it is destroyed.
//
// Every Platform Hub version control test writes the same server singleton, so none of them may
// call t.Parallel().
func TestAccPlatformHubVersionControlLibrarySettingsBasic(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	credentialName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_version_control_library_settings.test"
	credentialResourceName := "octopusdeploy_platform_hub_git_credential.test"
	dataSourceName := "data.octopusdeploy_platform_hub_version_control_settings.test"

	url := "https://github.com/acme/hello-world.git"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubVersionControlLibrarySettings(credentialName, url, "main", ".octopus", false, ""),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubVersionControlSettingsExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.PlatformHubVersionControlSettingsID),
					resource.TestCheckResourceAttr(resourceName, "url", url),
					resource.TestCheckResourceAttr(resourceName, "default_branch", "main"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus"),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "false"),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "0"),
					resource.TestCheckResourceAttrPair(resourceName, "git_credential_id", credentialResourceName, "id"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeReference, credentialResourceName, false, 0),
				),
			},
			{
				Config: testAccPlatformHubVersionControlLibrarySettings(credentialName, url, "develop", ".octopus/updated", true, `["release/*", "hotfix/*"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "default_branch", "develop"),
					resource.TestCheckResourceAttr(resourceName, "base_path", ".octopus/updated"),
					resource.TestCheckResourceAttr(resourceName, "protected_default_branch", "true"),
					resource.TestCheckResourceAttr(resourceName, "protected_branch_name_patterns.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protected_branch_name_patterns.*", "release/*"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protected_branch_name_patterns.*", "hotfix/*"),
					testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeReference, credentialResourceName, true, 2),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.PlatformHubVersionControlSettingsID,
				ImportStateVerify: true,
			},
			{
				Config: testAccPlatformHubVersionControlLibrarySettings(credentialName, url, "develop", ".octopus/updated", true, `["release/*", "hotfix/*"]`) +
					testAccPlatformHubVersionControlSettingsDataSource(resourceName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.PlatformHubVersionControlSettingsID),
					resource.TestCheckResourceAttr(dataSourceName, "url", url),
					resource.TestCheckResourceAttr(dataSourceName, "default_branch", "develop"),
					resource.TestCheckResourceAttr(dataSourceName, "base_path", ".octopus/updated"),
					resource.TestCheckResourceAttr(dataSourceName, "protected_default_branch", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "protected_branch_name_patterns.#", "2"),
					resource.TestCheckResourceAttr(dataSourceName, "credential_type", platformHubVersionControlCredentialTypeReference),
					resource.TestCheckResourceAttrPair(dataSourceName, "git_credential_id", credentialResourceName, "id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "github_connection_id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "username"),
				),
			},
			// Release the credential before the test destroys it.
			{
				Config: testAccPlatformHubGitCredentialForVersionControl(credentialName) + `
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

func testAccPlatformHubGitCredentialForVersionControl(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_git_credential" "test" {
  name     = "%s"
  username = "git-user"
  password = "not-a-real-password"
}
`, name)
}

// testAccPlatformHubVersionControlLibrarySettings writes the settings; protectedPatterns is an HCL
// list literal, or empty to leave the attribute out.
func testAccPlatformHubVersionControlLibrarySettings(credentialName, url, defaultBranch, basePath string, protectedDefaultBranch bool, protectedPatterns string) string {
	patterns := ""
	if protectedPatterns != "" {
		patterns = "\n  protected_branch_name_patterns = " + protectedPatterns
	}
	return testAccPlatformHubGitCredentialForVersionControl(credentialName) + fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_library_settings" "test" {
  url                      = "%s"
  default_branch           = "%s"
  base_path                = "%s"
  git_credential_id        = octopusdeploy_platform_hub_git_credential.test.id
  protected_default_branch = %t%s
}
`, url, defaultBranch, basePath, protectedDefaultBranch, patterns)
}

// testAccPlatformHubVersionControlSettingsDataSource reads the settings after the resource that
// writes them, so the data source sees the applied configuration.
func testAccPlatformHubVersionControlSettingsDataSource(dependsOn string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_version_control_settings" "test" {
  depends_on = [%s]
}
`, dependsOn)
}

// testAccCheckPlatformHubVersionControlOnServer reads the singleton through the API and compares the
// credential type, the credential ID (taken from credentialResourceName's id, when given) and the
// branch protection with what Terraform applied.
func testAccCheckPlatformHubVersionControlOnServer(credentialType string, credentialResourceName string, protectedDefaultBranch bool, protectedPatternCount int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		settings, err := getPlatformHubVersionControlSettings(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving platform hub version control settings: %s", err)
		}

		if settings.Credentials.Type != credentialType {
			return fmt.Errorf("the server holds %q credentials, expected %q", settings.Credentials.Type, credentialType)
		}

		if credentialResourceName != "" {
			rs, ok := s.RootModule().Resources[credentialResourceName]
			if !ok {
				return fmt.Errorf("not found: %s", credentialResourceName)
			}
			if settings.Credentials.ID != rs.Primary.ID {
				return fmt.Errorf("the server references credential %q, expected %q", settings.Credentials.ID, rs.Primary.ID)
			}
		}

		if settings.ProtectedDefaultBranch != protectedDefaultBranch {
			return fmt.Errorf("the server holds protected default branch %t, expected %t", settings.ProtectedDefaultBranch, protectedDefaultBranch)
		}

		if len(settings.ProtectedBranchNamePatterns) != protectedPatternCount {
			return fmt.Errorf("the server holds %d protected branch patterns, expected %d", len(settings.ProtectedBranchNamePatterns), protectedPatternCount)
		}

		return nil
	}
}
