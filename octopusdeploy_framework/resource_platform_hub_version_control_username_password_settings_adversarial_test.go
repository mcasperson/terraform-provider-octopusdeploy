package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccPlatformHubVersionControlUsernamePasswordSettingsAdversarial refuses at plan the
// values Octopus refuses at apply (blank fields, unparseable URL, whitespace in the branch,
// blank pattern) and confirms a branch-only update keeps branch protection on the server.
func TestAccPlatformHubVersionControlUsernamePasswordSettingsAdversarial(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	url := "https://github.com/acme/hello-world.git"
	refusals := []struct {
		name    string
		config  string
		message string
	}{
		{"blank url", advConfig("", "main", ".octopus", "test-user", "test-password", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"unparseable url", advConfig("not a url", "main", ".octopus", "test-user", "test-password", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"blank branch", advConfig(url, "", ".octopus", "test-user", "test-password", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+default\s+branch`},
		{"padded branch", advConfig(url, " main ", ".octopus", "test-user", "test-password", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"branch with space", advConfig(url, "my branch", ".octopus", "test-user", "test-password", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"blank base path", advConfig(url, "main", "", "test-user", "test-password", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+base\s+path`},
		{"blank username", advConfig(url, "main", ".octopus", "", "test-password", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+username`},
		{"whitespace username", advConfig(url, "main", ".octopus", "  ", "test-password", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+username`},
		{"empty password", advConfig(url, "main", ".octopus", "test-user", "", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+password`},
		{"blank pattern", advConfig(url, "main", ".octopus", "test-user", "test-password", "\n  protected_branch_name_patterns = [\"\"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
		{"padded pattern", advConfig(url, "main", ".octopus", "test-user", "test-password", "\n  protected_branch_name_patterns = [\" release/* \"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
	}

	steps := make([]resource.TestStep, 0, len(refusals)+3)
	for _, refused := range refusals {
		steps = append(steps, resource.TestStep{
			Config:      refused.config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(refused.message),
		})
	}
	steps = append(steps,
		resource.TestStep{
			Config: testPlatformHubVersionControlUsernamePasswordSettings(url, "main", ".octopus", "test-user", "test-password", true, `["release/*"]`),
			Check:  testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeUsernamePassword, "", true, 1),
		},
		// A branch-only update must not drop the protection the previous write set.
		resource.TestStep{
			Config: testPlatformHubVersionControlUsernamePasswordSettings(url, "develop", ".octopus", "test-user", "test-password", true, `["release/*"]`),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_platform_hub_version_control_username_password_settings.test", "protected_default_branch", "true"),
				testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeUsernamePassword, "", true, 1),
			),
		},
		// Hand the singleton back to anonymous settings.
		resource.TestStep{
			Config: `
resource "octopusdeploy_platform_hub_version_control_anonymous_settings" "test" {
  url            = "` + url + `"
  default_branch = "main"
  base_path      = ".octopus"
}`,
			Check: testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", false, 0),
		},
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func advConfig(url, defaultBranch, basePath, username, password, extra string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_username_password_settings" "test" {
  url            = %q
  default_branch = %q
  base_path      = %q
  username       = %q
  password       = %q%s
}`, url, defaultBranch, basePath, username, password, extra)
}
