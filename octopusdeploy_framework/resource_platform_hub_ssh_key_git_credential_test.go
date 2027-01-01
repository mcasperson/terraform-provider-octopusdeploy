package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The Platform Hub resource shares its wire types, expand and flatten with the
// space-scoped one, so the unit tests in resource_ssh_key_git_credential_test.go
// cover both; these tests cover the Platform Hub endpoints.

func TestAccPlatformHubSshKeyGitCredentialBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccPlatformHubSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubSshKeyGitCredentialConfig(localName, name, "first", "git", "deploy key", testSshKeyGitCredentialPrivateKey),
				Check: resource.ComposeTestCheckFunc(
					testAccPlatformHubSshKeyGitCredentialExists(resourceName),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^GitCredentials-\d+$`)),
					resource.TestCheckNoResourceAttr(resourceName, "space_id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", "first"),
					resource.TestCheckResourceAttr(resourceName, "username", "git"),
					resource.TestCheckResourceAttr(resourceName, "key_name", "deploy key"),
					resource.TestCheckResourceAttr(resourceName, "private_key_fingerprint", testSshKeyGitCredentialFingerprint),
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.enabled", "false"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"private_key", "passphrase"},
			},
		},
	})
}

func TestAccPlatformHubSshKeyGitCredentialUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccPlatformHubSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubSshKeyGitCredentialConfig(localName, name, "first", "git", "", testSshKeyGitCredentialPrivateKey),
			},
			{
				Config: testAccPlatformHubSshKeyGitCredentialConfig(localName, updatedName, "second", "deploy", "rotated", testSshKeyGitCredentialReplacementKey),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccPlatformHubSshKeyGitCredentialExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", "second"),
					resource.TestCheckResourceAttr(resourceName, "username", "deploy"),
					resource.TestCheckResourceAttr(resourceName, "key_name", "rotated"),
					resource.TestCheckResourceAttr(resourceName, "private_key_fingerprint", testSshKeyGitCredentialReplacementFingerprint),
				),
			},
			{
				Config: testAccPlatformHubSshKeyGitCredentialConfig(localName, updatedName, "second", "deploy", "rotated", testSshKeyGitCredentialReplacementKey),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

func testAccPlatformHubSshKeyGitCredentialConfig(localName, name, description, username, keyName, privateKey string) string {
	optional := ""
	if description != "" {
		optional += fmt.Sprintf("  description = %q\n", description)
	}
	if username != "" {
		optional += fmt.Sprintf("  username    = %q\n", username)
	}
	if keyName != "" {
		optional += fmt.Sprintf("  key_name    = %q\n", keyName)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_ssh_key_git_credential" "%[1]s" {
  name        = %[2]q
%[3]s  private_key = <<-EOT
%[4]sEOT
}
`, localName, name, optional, privateKey)
}

func testAccPlatformHubSshKeyGitCredentialExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		credential, err := getPlatformHubSshKeyGitCredential(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub SSH key Git credential %s: %s", rs.Primary.ID, err)
		}
		if credential.Details.PrivateKeyFingerprint == nil || *credential.Details.PrivateKeyFingerprint != rs.Primary.Attributes["private_key_fingerprint"] {
			return fmt.Errorf("Octopus holds a different key for %s than the state records", rs.Primary.ID)
		}
		return nil
	}
}

func testAccPlatformHubSshKeyGitCredentialCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_platform_hub_ssh_key_git_credential" {
			continue
		}
		if _, err := getPlatformHubSshKeyGitCredential(octoClient, rs.Primary.ID); err == nil {
			return fmt.Errorf("Platform Hub SSH key Git credential (%s) still exists", rs.Primary.ID)
		} else if !isSshKeyGitCredentialNotFound(err) {
			return fmt.Errorf("error checking Platform Hub SSH key Git credential %s was deleted: %s", rs.Primary.ID, err)
		}
	}
	return nil
}
