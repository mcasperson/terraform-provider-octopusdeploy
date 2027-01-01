package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccPlatformHubVersionControlGitHubSettingsAdversarial refuses at plan the values Octopus
// refuses at apply and the connection IDs Octopus stores verbatim as dangling references
// (padded, lower-case, non-numeric, wrong prefix), then confirms a branch-only update keeps
// branch protection on the server. Octopus accepts a nonexistent GitHubAppConnections-<number>
// ID, so the valid steps use the placeholder GitHubAppConnections-999, as the Basic test's
// documentation validation did; existence cannot be checked at plan.
func TestAccPlatformHubVersionControlGitHubSettingsAdversarial(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	url := "https://github.com/acme/hello-world.git"
	adv := func(id, u, branch, basePath, extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_github_settings" "test" {
  url                      = %q
  default_branch           = %q
  base_path                = %q
  github_connection_id     = %q%s
}`, u, branch, basePath, id, extra)
	}
	refusals := []struct {
		name    string
		config  string
		message string
	}{
		{"blank url", adv("GitHubAppConnections-999", "", "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"unparseable url", adv("GitHubAppConnections-999", "not a url", "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"blank branch", adv("GitHubAppConnections-999", url, "", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+default\s+branch`},
		{"padded branch", adv("GitHubAppConnections-999", url, " main ", ".octopus", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"branch with space", adv("GitHubAppConnections-999", url, "my branch", ".octopus", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"blank base path", adv("GitHubAppConnections-999", url, "main", "", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+base\s+path`},
		{"blank connection id", adv("", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+GitHub\s+App\s+connection\s+ID`},
		{"padded connection id", adv(" GitHubAppConnections-999 ", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+GitHub\s+App\s+connection\s+ID`},
		{"lower case connection id", adv("githubappconnections-999", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+GitHub\s+App\s+connection\s+ID`},
		{"wrong prefix connection id", adv("GitCredentials-999", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+GitHub\s+App\s+connection\s+ID`},
		{"non numeric connection id", adv("GitHubAppConnections-abc", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+GitHub\s+App\s+connection\s+ID`},
		{"blank pattern", adv("GitHubAppConnections-999", url, "main", ".octopus", "\n  protected_branch_name_patterns = [\"\"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
		{"padded pattern", adv("GitHubAppConnections-999", url, "main", ".octopus", "\n  protected_branch_name_patterns = [\" release/* \"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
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
			Config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_github_settings" "test" {
  url                      = %q
  default_branch           = "main"
  base_path                = ".octopus"
  github_connection_id     = "GitHubAppConnections-999"
  protected_default_branch = true
  protected_branch_name_patterns = ["release/*"]
}
`, url),
			Check: testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeGitHub, "", true, 1),
		},
	)
	steps = append(steps,
		resource.TestStep{
			ResourceName:      "octopusdeploy_platform_hub_version_control_github_settings.test",
			ImportState:       true,
			ImportStateId:     schemas.PlatformHubVersionControlSettingsID,
			ImportStateVerify: true,
		},
		// A branch-only update must not drop the protection the previous write set.
		resource.TestStep{
			Config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_github_settings" "test" {
  url                      = %q
  default_branch           = "develop"
  base_path                = ".octopus"
  github_connection_id     = "GitHubAppConnections-999"
  protected_default_branch = true
  protected_branch_name_patterns = ["release/*"]
}
`, url),
			Check: testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeGitHub, "", true, 1),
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
