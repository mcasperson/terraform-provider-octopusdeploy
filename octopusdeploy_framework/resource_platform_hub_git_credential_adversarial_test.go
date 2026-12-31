package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubgitcredential"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testPlatformHubGitCredentialAdversarialConfig(localName, name, description, username, password string, restrictions string) string {
	return fmt.Sprintf(`resource "octopusdeploy_platform_hub_git_credential" "%s" {
		name        = %q
		description = %q
		username    = %q
		password    = %q
		repository_restrictions = %s
	}`, localName, name, description, username, password, restrictions)
}

const testPlatformHubGitCredentialDisabledRestrictions = `{
			enabled              = false
			allowed_repositories = []
		}`

// Adversarial: values Octopus trims, refuses, or cannot store only at apply are
// refused while planning. Padded username and whitespace password round-trip
// verbatim, so they are accepted.
func TestAccPlatformHubGitCredentialRejectsInvalidValues(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	enabledEmpty := `{
			enabled              = true
			allowed_repositories = []
		}`
	disabledWithList := `{
			enabled              = false
			allowed_repositories = ["https://github.com/example/repo"]
		}`
	badURL := `{
			enabled              = true
			allowed_repositories = ["notaurl"]
		}`
	paddedURL := `{
			enabled              = true
			allowed_repositories = [" https://github.com/example/repo "]
		}`
	wildcardMid := `{
			enabled              = true
			allowed_repositories = ["https://github*.com/example/repo"]
		}`

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, "", "d", "u", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`must not be blank`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, "  "+name+"  ", "d", "u", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`white space`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, strings.Repeat("n", 201), "d", "u", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`200 characters`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "  d  ", "u", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`white space`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, strings.Repeat("d", 10241), "u", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`10240 characters`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`must not be blank`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "   ", "pw", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`must not be blank`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "u", "", testPlatformHubGitCredentialDisabledRestrictions), PlanOnly: true, ExpectError: regexp.MustCompile(`at least 1`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "u", "pw", enabledEmpty), PlanOnly: true, ExpectError: regexp.MustCompile(`Url allow list cannot be empty`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "u", "pw", disabledWithList), PlanOnly: true, ExpectError: regexp.MustCompile(`discards allowed_repositories`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "u", "pw", badURL), PlanOnly: true, ExpectError: regexp.MustCompile(`valid Git remote URL`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "u", "pw", paddedURL), PlanOnly: true, ExpectError: regexp.MustCompile(`white space`)},
			{Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", "u", "pw", wildcardMid), PlanOnly: true, ExpectError: regexp.MustCompile(`wildcard`)},
			{
				Config: testPlatformHubGitCredentialAdversarialConfig(localName, name, "d", " git ", "   ", testPlatformHubGitCredentialDisabledRestrictions),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_platform_hub_git_credential."+localName, "username", " git "),
					resource.TestCheckResourceAttr("octopusdeploy_platform_hub_git_credential."+localName, "password", "   "),
				),
			},
		},
	})
}

// Adversarial: importing an SSH key credential must fail rather than adopt it
// with an empty username, because this resource manages username/password only.
func TestAccPlatformHubGitCredentialImportRefusesSshKey(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccPlatformHubSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialPrivateKey),
				Check:  resource.TestCheckResourceAttr("octopusdeploy_platform_hub_ssh_key_git_credential."+localName, "name", name),
			},
			{
				Config:       testPlatformHubGitCredentialBasic(localName, name, "import probe"),
				ResourceName: "octopusdeploy_platform_hub_git_credential." + localName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources["octopusdeploy_platform_hub_ssh_key_git_credential."+localName].Primary.ID, nil
				},
				ExpectError: regexp.MustCompile(`octopusdeploy_platform_hub_ssh_key_git_credential`),
			},
		},
	})
}

// Adversarial: deleting the credential in Octopus after the plan was made must
// be a successful destroy, not a 404.
func TestAccPlatformHubGitCredentialDeletedBetweenPlanAndApply(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubGitCredentialBasic(localName, name, "description"),
				Check: func(s *terraform.State) error {
					rs := s.RootModule().Resources["octopusdeploy_platform_hub_git_credential."+localName]
					id = rs.Primary.ID
					return nil
				},
			},
			{
				Config: "# the credential is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("octopusdeploy_platform_hub_git_credential."+localName, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return platformhubgitcredential.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}
