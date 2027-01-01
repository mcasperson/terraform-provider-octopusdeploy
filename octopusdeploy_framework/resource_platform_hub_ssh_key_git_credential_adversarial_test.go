package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial: Octopus only fails an unparseable key, a space-padded key, or an
// encrypted key with a missing/wrong passphrase at apply, so all three are
// refused while planning now. An encrypted key with the right passphrase works.
func TestAccPlatformHubSshKeyGitCredentialRejectsInvalidPrivateKey(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(privateKey, passphrase string) string {
		optional := ""
		if passphrase != "" {
			optional += fmt.Sprintf("  passphrase = %q\n", passphrase)
		}
		return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_ssh_key_git_credential" "%[1]s" {
  name        = %[2]q
%[3]s  private_key = <<-EOT
%[4]s
EOT
}
`, localName, name, optional, privateKey)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("not-a-key", ""), PlanOnly: true, ExpectError: regexp.MustCompile(`valid OpenSSH or PEM`)},
			{Config: config("  "+testSshKeyGitCredentialPrivateKey, ""), PlanOnly: true, ExpectError: regexp.MustCompile(`space or tab`)},
			{Config: config(testSshKeyGitCredentialEncryptedKey, ""), PlanOnly: true, ExpectError: regexp.MustCompile(`passphrase`)},
			{Config: config(testSshKeyGitCredentialEncryptedKey, "wrong passphrase"), PlanOnly: true, ExpectError: regexp.MustCompile(`passphrase`)},
			{
				Config: config(testSshKeyGitCredentialEncryptedKey, testSshKeyGitCredentialEncryptedPassphrase),
				Check:  resource.TestCheckResourceAttr("octopusdeploy_platform_hub_ssh_key_git_credential."+localName, "private_key_fingerprint", testSshKeyGitCredentialEncryptedFingerprint),
			},
		},
	})
}

// Adversarial: deleting the credential in Octopus after the plan was made must
// be a successful destroy, not a 404.
func TestAccPlatformHubSshKeyGitCredentialDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccPlatformHubSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialPrivateKey),
				Check: func(s *terraform.State) error {
					rs := s.RootModule().Resources["octopusdeploy_platform_hub_ssh_key_git_credential."+localName]
					id = rs.Primary.ID
					return nil
				},
			},
			{
				Config: "# the credential is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("octopusdeploy_platform_hub_ssh_key_git_credential."+localName, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return deletePlatformHubSshKeyGitCredential(id)
					}),
				}},
			},
		},
	})
}

// Adversarial: importing a username/password Platform Hub credential, or an ID
// that names nothing, must fail rather than adopt it.
func TestAccPlatformHubSshKeyGitCredentialImportRefuses(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccPlatformHubSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubGitCredentialBasic(localName, name, "import probe"),
				Check:  resource.TestCheckResourceAttr("octopusdeploy_platform_hub_git_credential."+localName, "name", name),
			},
			{
				Config:       testPlatformHubGitCredentialBasic(localName, name, "import probe") + "\n" + testAccPlatformHubSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialPrivateKey),
				ResourceName: "octopusdeploy_platform_hub_ssh_key_git_credential." + localName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources["octopusdeploy_platform_hub_git_credential."+localName].Primary.ID, nil
				},
				ExpectError: regexp.MustCompile(`(?i)usernamepassword|not an SSH key|authenticates with`),
			},
			{
				Config:       testAccPlatformHubSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialPrivateKey),
				ResourceName: "octopusdeploy_platform_hub_ssh_key_git_credential." + localName,
				ImportState:  true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return "GitCredentials-999999999", nil
				},
				ExpectError: regexp.MustCompile(`(?i)non-existent`),
			},
		},
	})
}

func deletePlatformHubSshKeyGitCredential(id string) error {
	return newclient.Delete(octoClient.HttpSession(), platformHubSshKeyGitCredentialPath(id))
}
