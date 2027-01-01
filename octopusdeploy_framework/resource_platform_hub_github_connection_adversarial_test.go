package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccPlatformHubGitHubConnectionAdversarial refuses at plan the IDs Octopus
// would normalise (leading zeros) or refuse at apply (blank, non-numeric,
// outside the 64-bit range, duplicated once trimmed). The token gate on the
// live server masks repository-ID parsing behind "no valid GitHub token", so
// the plan-time refusal is the only place these can be caught reliably; the
// final step confirms a canonical shape still plans (it fails at apply on the
// missing GitHub token, not on a validator).
func TestAccPlatformHubGitHubConnectionAdversarial(t *testing.T) {
	t.Parallel()
	config := func(installationID string, repositoryIDs string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_github_connection" "test" {
  installation_id = %q
  repository_ids  = [%s]
}`, installationID, repositoryIDs)
	}
	refusals := []struct {
		name    string
		config  string
		message string
	}{
		{"blank installation id", config("", `"100"`), `Invalid\s+GitHub\s+App\s+installation\s+ID`},
		{"whitespace installation id", config("  ", `"100"`), `Invalid\s+GitHub\s+App\s+installation\s+ID`},
		{"leading zero installation id", config("042", `"100"`), `has\s+leading\s+zeros`},
		{"above int64 installation id", config("9223372036854775808", `"100"`), `out\s+of\s+range`},
		{"blank repository id", config("42", `""`), `Invalid\s+GitHub\s+repository\s+ID`},
		{"non numeric repository id", config("42", `"abc"`), `Invalid\s+GitHub\s+repository\s+ID`},
		{"leading zero repository id", config("42", `"0100"`), `has\s+leading\s+zeros`},
		{"above int64 repository id", config("42", `"9223372036854775808"`), `out\s+of\s+range`},
		{"duplicate repository id after trim", config("42", `"100", " 100 "`), `same\s+repository\s+ID`},
		{"empty repository ids", config("42", ``), `at least`},
	}

	steps := make([]resource.TestStep, 0, len(refusals)+1)
	for _, refused := range refusals {
		steps = append(steps, resource.TestStep{
			Config:      refused.config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(refused.message),
		})
	}
	steps = append(steps, resource.TestStep{
		Config:      config("42", `"100", "200"`),
		ExpectError: regexp.MustCompile(`no\s+valid\s+GitHub\s+token`),
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}
