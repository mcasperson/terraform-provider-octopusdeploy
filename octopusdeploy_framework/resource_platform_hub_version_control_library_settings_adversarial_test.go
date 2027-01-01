package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccPlatformHubVersionControlLibrarySettingsAdversarial refuses at plan the values
// Octopus refuses at apply, and the credential IDs Octopus stores verbatim as dangling
// references (padded, lower-case, wrong prefix), then confirms a branch-only update keeps
// branch protection on the server.
func TestAccPlatformHubVersionControlLibrarySettingsAdversarial(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	url := "https://github.com/acme/hello-world.git"
	adv := func(id, u, branch, basePath, extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_library_settings" "test" {
  url                      = %q
  default_branch           = %q
  base_path                = %q
  git_credential_id        = %q%s
}`, u, branch, basePath, id, extra)
	}
	refusals := []struct {
		name    string
		config  string
		message string
	}{
		{"blank url", adv("GitCredentials-1", "", "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"unparseable url", adv("GitCredentials-1", "not a url", "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"blank branch", adv("GitCredentials-1", url, "", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+default\s+branch`},
		{"padded branch", adv("GitCredentials-1", url, " main ", ".octopus", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"branch with space", adv("GitCredentials-1", url, "my branch", ".octopus", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"blank base path", adv("GitCredentials-1", url, "main", "", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+base\s+path`},
		{"blank credential id", adv("", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+Git\s+credential\s+ID`},
		{"padded credential id", adv(" GitCredentials-1 ", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+Git\s+credential\s+ID`},
		{"lower case credential id", adv("gitcredentials-1", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+Git\s+credential\s+ID`},
		{"wrong prefix credential id", adv("Spaces-1", url, "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+Git\s+credential\s+ID`},
		{"blank pattern", adv("GitCredentials-1", url, "main", ".octopus", "\n  protected_branch_name_patterns = [\"\"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
		{"padded pattern", adv("GitCredentials-1", url, "main", ".octopus", "\n  protected_branch_name_patterns = [\" release/* \"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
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
			Config: testAccPlatformHubVersionControlLibrarySettings("advlibcred", url, "main", ".octopus", true, `["release/*"]`),
			Check:  testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeReference, "octopusdeploy_platform_hub_git_credential.test", true, 1),
		},
		// A branch-only update must not drop the protection the previous write set.
		resource.TestStep{
			Config: testAccPlatformHubVersionControlLibrarySettings("advlibcred", url, "develop", ".octopus", true, `["release/*"]`),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_platform_hub_version_control_library_settings.test", "protected_default_branch", "true"),
				testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeReference, "octopusdeploy_platform_hub_git_credential.test", true, 1),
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
