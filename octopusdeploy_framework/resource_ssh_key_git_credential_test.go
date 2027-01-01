package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Throwaway Ed25519 keys generated for these tests with ssh-keygen. They grant
// access to nothing. Octopus parses the key and computes its fingerprint, so a
// fixture has to be a real key rather than placeholder text.
const (
	testSshKeyGitCredentialPrivateKey = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
QyNTUxOQAAACAQOn+J3d2xQTmbtNOibn9LRIk0652oLLx0iZSjgtGYKQAAAJhaZgTTWmYE
0wAAAAtzc2gtZWQyNTUxOQAAACAQOn+J3d2xQTmbtNOibn9LRIk0652oLLx0iZSjgtGYKQ
AAAED5NMdJXAc+qJei9bMrDaQhJ6y2JW4kxlD44ifRAJJOFxA6f4nd3bFBOZu006Juf0tE
iTTrnagsvHSJlKOC0ZgpAAAAEnRlcnJhZm9ybS1hY2MtdGVzdAECAw==
-----END OPENSSH PRIVATE KEY-----
`
	testSshKeyGitCredentialFingerprint = "SHA256:2U9gOkcQmm46uHBsXknVloPps+HQM7rMlykGe6s8fRc"

	testSshKeyGitCredentialReplacementKey = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
QyNTUxOQAAACDvL+CD7/gGZuV/WKsEXOiOOwBJO4JLuTo9ub0i0QDaQAAAAJiWPY58lj2O
fAAAAAtzc2gtZWQyNTUxOQAAACDvL+CD7/gGZuV/WKsEXOiOOwBJO4JLuTo9ub0i0QDaQA
AAAEBDnq1qycSkii+J1dLtOnZIWxguToHB+synEQVR4SqkM+8v4IPv+AZm5X9YqwRc6I47
AEk7gku5Oj25vSLRANpAAAAAFHRlcnJhZm9ybS1hY2MtdGVzdC0yAQ==
-----END OPENSSH PRIVATE KEY-----
`
	testSshKeyGitCredentialReplacementFingerprint = "SHA256:vfG/iIPaTvpbkRG1QOPsQSaQ5zTsDuMBaPC0vCtqUXk"

	// Encrypted with the passphrase below (bcrypt KDF, aes256-ctr).
	testSshKeyGitCredentialEncryptedKey = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAACmFlczI1Ni1jdHIAAAAGYmNyeXB0AAAAGAAAABBytboBxi
hNh2+/ptGUAAcAAAAAGAAAAAEAAAAzAAAAC3NzaC1lZDI1NTE5AAAAINKW9Gg4ba2CUDBw
FV0SVpM03qAkIzuH+J4JGoiYFbqCAAAAoISKLSg3Yu4h8hJBJtMu4gwpWM3bpdiAMQvhf9
Sa00u78F0eHvV0kbc+1ToApfP7gBHUga31PDAez60nWdJ32BPgqLF5fnhPl7ZYCsnsuaGo
qTVJ6N+znn9HfPT7waRGG2pCSpAUUtLULga+XFmliJGDxNCulZf1NHTqpsWc7Tdu753Ocy
9x6H89Ayrj2kUQ5GF2xFy0thcvS4fepdGXHM8=
-----END OPENSSH PRIVATE KEY-----
`
	testSshKeyGitCredentialEncryptedPassphrase  = "Passphrase01!"
	testSshKeyGitCredentialEncryptedFingerprint = "SHA256:iUVS7PQHE3Aljh0b0fEYn+LLR0JiCzVnFR4rTkoxlfA"

	// A known host whose public key is the public half of the first test key;
	// Octopus only checks that the host of each allowed repository is known.
	testSshKeyGitCredentialKnownHostKey = "AAAAC3NzaC1lZDI1NTE5AAAAIBA6f4nd3bFBOZu006Juf0tEiTTrnagsvHSJlKOC0Zgp"
)

// ---- acceptance tests -----------------------------------------------------------

func TestAccSshKeyGitCredentialBasic(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "first", "git", "deploy key", testSshKeyGitCredentialPrivateKey, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccSshKeyGitCredentialExists(resourceName),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^GitCredentials-\d+$`)),
					resource.TestCheckResourceAttrSet(resourceName, "space_id"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", "first"),
					resource.TestCheckResourceAttr(resourceName, "username", "git"),
					resource.TestCheckResourceAttr(resourceName, "key_name", "deploy key"),
					resource.TestCheckResourceAttr(resourceName, "private_key_fingerprint", testSshKeyGitCredentialFingerprint),
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.allowed_repositories.#", "0"),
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

// Every attribute except the username is changed in place, including the key:
// Octopus keeps the credential's ID, and the fingerprint follows the new key.
func TestAccSshKeyGitCredentialUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "first", "git", "first key", testSshKeyGitCredentialPrivateKey, ""),
				Check:  resource.TestCheckResourceAttr(resourceName, "private_key_fingerprint", testSshKeyGitCredentialFingerprint),
			},
			{
				Config: testAccSshKeyGitCredentialConfig(localName, updatedName, "second", "deploy", "", testSshKeyGitCredentialReplacementKey, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccSshKeyGitCredentialExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", "second"),
					resource.TestCheckResourceAttr(resourceName, "username", "deploy"),
					resource.TestCheckResourceAttr(resourceName, "key_name", ""),
					resource.TestCheckResourceAttr(resourceName, "private_key_fingerprint", testSshKeyGitCredentialReplacementFingerprint),
				),
			},
			{
				Config: testAccSshKeyGitCredentialConfig(localName, updatedName, "second", "deploy", "", testSshKeyGitCredentialReplacementKey, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

// Octopus ignores an empty username on modify, so removing one replaces the
// credential instead of leaving the old username behind.
func TestAccSshKeyGitCredentialRemovingUsernameReplaces(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialPrivateKey, ""),
				Check:  resource.TestCheckResourceAttr(resourceName, "username", "git"),
			},
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "", "", "", testSshKeyGitCredentialPrivateKey, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccSshKeyGitCredentialExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "username", ""),
				),
			},
		},
	})
}

// Octopus decrypts an encrypted key with the passphrase and stores the
// decrypted key, so the fingerprint is that of the key pair, not the file.
func TestAccSshKeyGitCredentialEncryptedKey(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialEncryptedKey, "wrong passphrase"),
				// The exact wording is the server's; any rejection of the key will do.
				ExpectError: regexp.MustCompile(`(?i)(passphrase|private\s*key)`),
			},
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialEncryptedKey, testSshKeyGitCredentialEncryptedPassphrase),
				Check: resource.ComposeTestCheckFunc(
					testAccSshKeyGitCredentialExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "private_key_fingerprint", testSshKeyGitCredentialEncryptedFingerprint),
				),
			},
		},
	})
}

// Allowed repositories of an SSH key credential must be SSH URLs whose hosts are
// known hosts, so the fixture registers the host first.
func TestAccSshKeyGitCredentialRepositoryRestrictions(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	host := strings.ToLower(acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)) + ".example.com"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSshKeyGitCredentialRestrictedConfig(localName, name, host, true),
				Check: resource.ComposeTestCheckFunc(
					testAccSshKeyGitCredentialExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.allowed_repositories.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "repository_restrictions.allowed_repositories.*", "git@"+host+":example/first.git"),
					resource.TestCheckTypeSetElemAttr(resourceName, "repository_restrictions.allowed_repositories.*", "ssh://git@"+host+"/example/second.git"),
				),
			},
			{
				Config: testAccSshKeyGitCredentialRestrictedConfig(localName, name, host, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "repository_restrictions.allowed_repositories.#", "0"),
				),
			},
		},
	})
}

// Adversarial: Octopus trims the name and 500s on a name over 200 characters,
// so both are refused while planning rather than surfacing as an
// inconsistent result or a database error at apply.
func TestAccSshKeyGitCredentialRejectsPaddedName(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_ssh_key_git_credential" "%[1]s" {
  name        = " %[2]s "
  private_key = <<-EOT
%[3]sEOT
}
`, localName, name, testSshKeyGitCredentialPrivateKey),
				ExpectError: regexp.MustCompile(`white space`),
			},
		},
	})
}

// Adversarial: an enabled restriction with no repositories is refused by
// Octopus, and a disabled restriction discards its list, so both shapes are
// refused while planning instead of failing or never converging.
func TestAccSshKeyGitCredentialRejectsUnusableRestrictions(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(enabled bool, repos string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_ssh_key_git_credential" "%[1]s" {
  name        = "%[2]s"
  private_key = <<-EOT
%[3]sEOT
  repository_restrictions = {
    enabled              = %[4]t
    allowed_repositories = %[5]s
  }
}
`, localName, name, testSshKeyGitCredentialPrivateKey, enabled, repos)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(true, "[]"), ExpectError: regexp.MustCompile(`empty allowed_repositories`)},
			{Config: config(false, `["git@github.com:org/repo.git"]`), ExpectError: regexp.MustCompile(`discards allowed_repositories`)},
		},
	})
}

// Adversarial: import accepts <space-id>:<id> as well as a bare ID, looked up
// in the provider's space.
func TestAccSshKeyGitCredentialImportCompositeID(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_key_git_credential." + localName
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccSshKeyGitCredentialCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSshKeyGitCredentialConfig(localName, name, "", "git", "", testSshKeyGitCredentialPrivateKey, ""),
			},
			{
				ResourceName: resourceName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources[resourceName]
					return "Spaces-1:" + rs.Primary.ID, nil
				},
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"private_key", "passphrase"},
			},
		},
	})
}

func TestAccSshKeyGitCredentialRejectsHttpsRepository(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_ssh_key_git_credential" "%[1]s" {
  name        = "%[2]s"
  private_key = <<-EOT
%[3]sEOT
  repository_restrictions = {
    enabled              = true
    allowed_repositories = ["https://github.com/example/repo.git"]
  }
}
`, localName, name, testSshKeyGitCredentialPrivateKey),
				ExpectError: regexp.MustCompile(`(?i)ssh://\s+or\s+SCP-style`),
			},
		},
	})
}

// ---- helpers ----------------------------------------------------------------------

func testAccSshKeyGitCredentialConfig(localName, name, description, username, keyName, privateKey, passphrase string) string {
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
	if passphrase != "" {
		optional += fmt.Sprintf("  passphrase  = %q\n", passphrase)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_ssh_key_git_credential" "%[1]s" {
  name        = %[2]q
%[3]s  private_key = <<-EOT
%[4]sEOT
}
`, localName, name, optional, privateKey)
}

func testAccSshKeyGitCredentialRestrictedConfig(localName, name, host string, enabled bool) string {
	restrictions := `
  repository_restrictions = {
    enabled              = false
    allowed_repositories = []
  }`
	if enabled {
		restrictions = fmt.Sprintf(`
  repository_restrictions = {
    enabled              = true
    allowed_repositories = [
      "git@%[1]s:example/first.git",
      "ssh://git@%[1]s/example/second.git",
    ]
  }`, host)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_ssh_known_host" "%[1]s" {
  host       = %[3]q
  key_type   = "ssh-ed25519"
  public_key = %[4]q
}

resource "octopusdeploy_ssh_key_git_credential" "%[1]s" {
  name        = %[2]q
  private_key = <<-EOT
%[5]sEOT
%[6]s

  depends_on = [octopusdeploy_ssh_known_host.%[1]s]
}
`, localName, name, host, testSshKeyGitCredentialKnownHostKey, testSshKeyGitCredentialPrivateKey, restrictions)
}

func testAccSshKeyGitCredentialExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		credential, err := getSshKeyGitCredential(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving SSH key Git credential %s: %s", rs.Primary.ID, err)
		}
		if credential.Details.PrivateKeyFingerprint == nil || *credential.Details.PrivateKeyFingerprint != rs.Primary.Attributes["private_key_fingerprint"] {
			return fmt.Errorf("Octopus holds a different key for %s than the state records", rs.Primary.ID)
		}
		return nil
	}
}

func testAccSshKeyGitCredentialCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_ssh_key_git_credential" {
			continue
		}
		if _, err := getSshKeyGitCredential(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID); err == nil {
			return fmt.Errorf("SSH key Git credential (%s) still exists", rs.Primary.ID)
		} else if !isSshKeyGitCredentialNotFound(err) {
			return fmt.Errorf("error checking SSH key Git credential %s was deleted: %s", rs.Primary.ID, err)
		}
	}
	return nil
}
