package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccPlatformHubVersionControlAnonymousSettingsAdversarial refuses at plan the values
// Octopus refuses at apply (blank/unparseable URL, blank/padded/space branch, blank base path,
// blank/padded protected patterns), then confirms branch protection survives a branch-only
// update and that the settings import.
func TestAccPlatformHubVersionControlAnonymousSettingsAdversarial(t *testing.T) {
	parallelExclusive(t, "platform_hub_version_control")
	url := "https://github.com/acme/hello-world.git"
	adv := func(u, branch, basePath, extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_version_control_anonymous_settings" "test" {
  url            = %q
  default_branch = %q
  base_path      = %q%s
}`, u, branch, basePath, extra)
	}
	refusals := []struct {
		name    string
		config  string
		message string
	}{
		{"blank url", adv("", "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"unparseable url", adv("not a url", "main", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+URL`},
		{"blank branch", adv(url, "", ".octopus", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+default\s+branch`},
		{"padded branch", adv(url, " main ", ".octopus", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"branch with space", adv(url, "my branch", ".octopus", ""), `not\s+a\s+valid\s+branch\s+name`},
		{"blank base path", adv(url, "main", "", ""), `Invalid\s+Platform\s+Hub\s+version\s+control\s+base\s+path`},
		{"blank pattern", adv(url, "main", ".octopus", "\n  protected_branch_name_patterns = [\"\"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
		{"padded pattern", adv(url, "main", ".octopus", "\n  protected_branch_name_patterns = [\" release/* \"]"), `Invalid\s+protected\s+branch\s+name\s+pattern`},
	}

	steps := make([]resource.TestStep, 0, len(refusals)+4)
	for _, refused := range refusals {
		steps = append(steps, resource.TestStep{
			Config:      refused.config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(refused.message),
		})
	}
	steps = append(steps,
		resource.TestStep{
			Config: testPlatformHubVersionControlAnonymousSettings(url, "main", ".octopus", true, `["release/*"]`),
			Check:  testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", true, 1),
		},
		resource.TestStep{
			ResourceName:      "octopusdeploy_platform_hub_version_control_anonymous_settings.test",
			ImportState:       true,
			ImportStateId:     schemas.PlatformHubVersionControlSettingsID,
			ImportStateVerify: true,
		},
		// A branch-only update must not drop the protection the previous write set.
		resource.TestStep{
			Config: testPlatformHubVersionControlAnonymousSettings(url, "develop", ".octopus", true, `["release/*"]`),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("octopusdeploy_platform_hub_version_control_anonymous_settings.test", "protected_default_branch", "true"),
				testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", true, 1),
			),
		},
		// Hand the singleton back to plain anonymous settings.
		resource.TestStep{

			Config: testPlatformHubVersionControlAnonymousSettings(url, "main", ".octopus", false, ""),
			Check:  testAccCheckPlatformHubVersionControlOnServer(platformHubVersionControlCredentialTypeAnonymous, "", false, 0),
		},
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}
