package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The fixture holds two SSH key credentials and one username/password
// credential sharing a name prefix, so the type filter is what separates them.
func TestAccDataSourceSshKeyGitCredentials(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	prefix := strings.ToLower(acctest.RandStringFromCharSet(12, acctest.CharSetAlpha))
	dataSourceName := "data.octopusdeploy_ssh_key_git_credentials." + localName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceSshKeyGitCredentialsConfig(localName, prefix, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(dataSourceName, "ssh_key_git_credentials.*", map[string]string{
						"name":                    prefix + "-first",
						"username":                "git",
						"key_name":                "first key",
						"private_key_fingerprint": testSshKeyGitCredentialFingerprint,
					}),
					resource.TestCheckTypeSetElemNestedAttrs(dataSourceName, "ssh_key_git_credentials.*", map[string]string{
						"name":                    prefix + "-second",
						"private_key_fingerprint": testSshKeyGitCredentialReplacementFingerprint,
					}),
					resource.TestCheckTypeSetElemAttrPair(dataSourceName, "ssh_key_git_credentials.*.id",
						"octopusdeploy_ssh_key_git_credential."+localName+"_first", "id"),
					resource.TestCheckResourceAttrSet(dataSourceName, "ssh_key_git_credentials.0.space_id"),
					// No key material is exposed.
					resource.TestCheckNoResourceAttr(dataSourceName, "ssh_key_git_credentials.0.private_key"),
					resource.TestCheckNoResourceAttr(dataSourceName, "ssh_key_git_credentials.0.passphrase"),
				),
			},
			{
				Config: testAccDataSourceSshKeyGitCredentialsConfig(localName, prefix, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.#", "1"),
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.0.name", prefix+"-second"),
				),
			},
		},
	})
}

func TestAccDataSourcePlatformHubSshKeyGitCredentials(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	prefix := strings.ToLower(acctest.RandStringFromCharSet(12, acctest.CharSetAlpha))
	dataSourceName := "data.octopusdeploy_platform_hub_ssh_key_git_credentials." + localName

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_ssh_key_git_credential" "%[1]s" {
  name        = "%[2]s-ssh"
  username    = "git"
  private_key = <<-EOT
%[3]sEOT
}

resource "octopusdeploy_platform_hub_git_credential" "%[1]s" {
  name     = "%[2]s-password"
  username = "user"
  password = "Password01!"
}

data "octopusdeploy_platform_hub_ssh_key_git_credentials" "%[1]s" {
  partial_name = "%[2]s"
  depends_on = [
    octopusdeploy_platform_hub_ssh_key_git_credential.%[1]s,
    octopusdeploy_platform_hub_git_credential.%[1]s,
  ]
}
`, localName, prefix, testSshKeyGitCredentialPrivateKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.#", "1"),
					resource.TestCheckResourceAttrPair(dataSourceName, "ssh_key_git_credentials.0.id",
						"octopusdeploy_platform_hub_ssh_key_git_credential."+localName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.0.name", prefix+"-ssh"),
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.0.username", "git"),
					resource.TestCheckResourceAttr(dataSourceName, "ssh_key_git_credentials.0.private_key_fingerprint", testSshKeyGitCredentialFingerprint),
					resource.TestCheckNoResourceAttr(dataSourceName, "ssh_key_git_credentials.0.space_id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "ssh_key_git_credentials.0.private_key"),
				),
			},
		},
	})
}

// With exactName set the data source narrows to one credential by its whole
// name; otherwise it lists everything with the prefix.
func testAccDataSourceSshKeyGitCredentialsConfig(localName, prefix string, exactName bool) string {
	filter := fmt.Sprintf(`partial_name = "%s"`, prefix)
	if exactName {
		filter = fmt.Sprintf(`name = "%s-SECOND"`, prefix)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_ssh_key_git_credential" "%[1]s_first" {
  name        = "%[2]s-first"
  username    = "git"
  key_name    = "first key"
  private_key = <<-EOT
%[3]sEOT
}

resource "octopusdeploy_ssh_key_git_credential" "%[1]s_second" {
  name        = "%[2]s-second"
  private_key = <<-EOT
%[4]sEOT
}

resource "octopusdeploy_git_credential" "%[1]s_password" {
  name     = "%[2]s-password"
  username = "user"
  password = "Password01!"
}

data "octopusdeploy_ssh_key_git_credentials" "%[1]s" {
  %[5]s
  depends_on = [
    octopusdeploy_ssh_key_git_credential.%[1]s_first,
    octopusdeploy_ssh_key_git_credential.%[1]s_second,
    octopusdeploy_git_credential.%[1]s_password,
  ]
}
`, localName, prefix, testSshKeyGitCredentialPrivateKey, testSshKeyGitCredentialReplacementKey, filter)
}
