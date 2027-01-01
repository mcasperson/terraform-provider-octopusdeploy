package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// These are public keys in the form a known_hosts file writes them, so that the
// acceptance tests exercise the same shape an author supplies.
const (
	testAccSSHKnownHostPublicKey        = "AAAAC3NzaC1lZDI1NTE5AAAAIN3Pc9Q2Xp/wK0IPJCBzR816BfkbRoAuwqn3d9abY2fc"
	testAccSSHKnownHostReplacementKey   = "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	testAccSSHKnownHostMalformedKeyBody = "not-base64!"
	// A genuine ssh-rsa blob, so the bracketed-host test does not pair an
	// ssh-rsa key_type with an ed25519 key.
	testAccSSHKnownHostRSAPublicKey = "AAAAB3NzaC1yc2EAAAADAQABAAABAQC0dSzEO9SG9bR9FQUcKtsMjtVdyfHYAAfphID/MNysNloU+uFa+aOcbB3dZQ2ylAA9PmDSJnPwpKEDXPUAxB77fLiBwptXkDkgnQH+nPvM8x5lhdlll1GgMqHPAxODXB6mjAsbRJKV7XU/ektD4eBqD1w2ZDGMlIBodUPKEQIZxk2j9fGWpPd0VAqIJ0XAPuLDECoBJRG3LD63kJ+uLAsCgNZ6m198kpcsjJXP1IIIo9S2XgrwjcuqzYXIHaZMGVY+3dfsjDwiVj6F9flVtdmvljTLaem/A2dZQJtNnjdEJKTF0TKO9wxWp9B4Cm4cHMgbqgMYBoBEtsUDogu88dsN"
)

func TestAccSSHKnownHostBasic(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_ssh_known_host." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSSHKnownHostConfig(name, host, "ssh-ed25519", testAccSSHKnownHostPublicKey),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSSHKnownHostExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "host", host),
					resource.TestCheckResourceAttr(resourceName, "key_type", "ssh-ed25519"),
					resource.TestCheckResourceAttr(resourceName, "public_key", testAccSSHKnownHostPublicKey),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^SshKnownHosts-\d+$`)),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// A known host that is addressed on a non-default host and port is stored
// exactly as it is written, which is how Octopus matches it when it connects.
func TestAccSSHKnownHostBracketedHostAndPort(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_ssh_known_host." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSSHKnownHostConfig(name, "[ssh.example.com]:443", "ssh-rsa", testAccSSHKnownHostRSAPublicKey),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSSHKnownHostExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "host", "[ssh.example.com]:443"),
					resource.TestCheckResourceAttr(resourceName, "key_type", "ssh-rsa"),
				),
			},
		},
	})
}

// A known host carries nothing but its host, its key type and its key, all of
// which require replacement, so Octopus has no modify endpoint to change one.
func TestAccSSHKnownHostReplacement(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_ssh_known_host." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSSHKnownHostConfig(name, host, "ssh-ed25519", testAccSSHKnownHostPublicKey),
			},
			{
				Config: testAccSSHKnownHostConfig(name, host, "ssh-ed25519", testAccSSHKnownHostReplacementKey),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSSHKnownHostExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "public_key", testAccSSHKnownHostReplacementKey),
					testAccCheckSSHKnownHostAbsentWithPublicKey(host, testAccSSHKnownHostPublicKey),
				),
			},
		},
	})
}

// Octopus adds known hosts as a set, so a second entry for a key it already
// holds answers with the known host it already has rather than a duplicate.
func TestAccSSHKnownHostAdoptsKnownHostOctopusAlreadyHolds(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	firstResourceName := "octopusdeploy_ssh_known_host." + name + "_first"
	secondResourceName := "octopusdeploy_ssh_known_host." + name + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSSHKnownHostDuplicateConfig(name, host, testAccSSHKnownHostPublicKey),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSSHKnownHostExists(firstResourceName),
					testAccCheckSSHKnownHostExists(secondResourceName),
					resource.TestCheckResourceAttrPair(firstResourceName, "id", secondResourceName, "id"),
				),
			},
		},
	})
}

// Octopus dedupes case-insensitively and keeps the first casing it stored,
// so a mixed-case entry must stay in state exactly as configured rather
// than flipping to the stored casing on every refresh.
func TestAccSSHKnownHostPreservesConfiguredCase(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".Example.COM"
	resourceName := "octopusdeploy_ssh_known_host." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccSSHKnownHostConfig(name, host, "SSH-ED25519", testAccSSHKnownHostPublicKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "host", host),
					resource.TestCheckResourceAttr(resourceName, "key_type", "SSH-ED25519"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSSHKnownHostValidatesAttributes(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				// Octopus parses the entry the three attributes are composed
				// into, so whitespace inside one of them would silently move
				// the boundary between fields.
				Config:      testAccSSHKnownHostConfig(name, "git example.com", "ssh-ed25519", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)cannot\s+contain\s+whitespace`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "", "ssh-ed25519", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+at\s+least`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "git.example.com", "", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+at\s+least`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "git.example.com", "ssh-ed25519", testAccSSHKnownHostMalformedKeyBody),
				ExpectError: regexp.MustCompile(`(?i)must\s+be\s+a\s+base64\s+encoded\s+key`),
			},
			{
				// Octopus matches hosts exactly, so a wildcard or a
				// comma-separated list can never be trusted on connect.
				Config:      testAccSSHKnownHostConfig(name, "*", "ssh-ed25519", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)single host`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "a.example.com,b.example.com", "ssh-ed25519", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)single host`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "[git.example.com]", "ssh-ed25519", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)bracketed host and numeric port`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "git.example.com", "ssh-unknown123", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)not a recognised SSH key type`),
			},
			{
				// "Q" is not decodable base64 of length 4, and a blob
				// whose embedded algorithm differs from key_type would
				// misdescribe the key Octopus actually checks.
				Config:      testAccSSHKnownHostConfig(name, "git.example.com", "ssh-ed25519", "Q"),
				ExpectError: regexp.MustCompile(`(?i)must\s+be\s+a\s+base64\s+encoded\s+key`),
			},
			{
				Config:      testAccSSHKnownHostConfig(name, "git.example.com", "ssh-rsa", testAccSSHKnownHostPublicKey),
				ExpectError: regexp.MustCompile(`(?i)does not match the algorithm`),
			},
		},
	})
}

func TestSSHKnownHostPaths(t *testing.T) {
	require.Equal(t, "/api/sshknownhosts", sshKnownHostsPath())
	require.Equal(t, "/api/sshknownhosts/SshKnownHosts-1", sshKnownHostPath("SshKnownHosts-1"))
}

func TestSSHKnownHostEntry(t *testing.T) {
	// The entry is what Octopus parses, so the three parts are separated by the
	// single spaces its parser splits on.
	require.Equal(t,
		"git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleKey==",
		sshKnownHostEntry("git.example.com", "ssh-ed25519", "AAAAC3NzaC1lZDI1NTE5AAAAIExampleKey=="))
	require.Equal(t,
		"[ssh.github.com]:443 ssh-rsa AAAAB3NzaC1yc2E",
		sshKnownHostEntry("[ssh.github.com]:443", "ssh-rsa", "AAAAB3NzaC1yc2E"))
}

func TestSSHKnownHostKeyAlgorithm(t *testing.T) {
	algorithm, err := schemas.SSHKnownHostKeyAlgorithm(testAccSSHKnownHostPublicKey)
	require.NoError(t, err)
	require.Equal(t, "ssh-ed25519", algorithm)

	_, err = schemas.SSHKnownHostKeyAlgorithm("Q")
	require.Error(t, err)
	_, err = schemas.SSHKnownHostKeyAlgorithm("QUJD") // decodes, but is not a wire-format blob
	require.Error(t, err)
}

func TestFlattenSSHKnownHost(t *testing.T) {
	knownHost := &sshKnownHost{
		ID:        "SshKnownHosts-1",
		Host:      "[ssh.github.com]:443",
		KeyType:   "ssh-ed25519",
		PublicKey: "AAAAC3NzaC1lZDI1NTE5AAAAIExampleKey",
	}

	var model schemas.SSHKnownHostResourceModel
	flattenSSHKnownHost(knownHost, &model)

	require.Equal(t, "SshKnownHosts-1", model.ID.ValueString())
	require.Equal(t, "[ssh.github.com]:443", model.Host.ValueString())
	require.Equal(t, "ssh-ed25519", model.KeyType.ValueString())
	require.Equal(t, "AAAAC3NzaC1lZDI1NTE5AAAAIExampleKey", model.PublicKey.ValueString())
}

func TestFlattenSSHKnownHostForDataSource(t *testing.T) {
	value, diags := flattenSSHKnownHostForDataSource(&sshKnownHost{
		ID:        "SshKnownHosts-1",
		Host:      "git.example.com",
		KeyType:   "ssh-rsa",
		PublicKey: "AAAAB3NzaC1yc2E",
	})
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("SshKnownHosts-1"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("git.example.com"), object.Attributes()["host"])
	require.Equal(t, types.StringValue("ssh-rsa"), object.Attributes()["key_type"])
	require.Equal(t, types.StringValue("AAAAB3NzaC1yc2E"), object.Attributes()["public_key"])
}

func TestFilterSshKnownHosts(t *testing.T) {
	knownHosts := []*sshKnownHost{
		{ID: "SshKnownHosts-1", Host: "git.example.com", KeyType: "ssh-rsa"},
		{ID: "SshKnownHosts-2", Host: "Git.Example.COM Archive", KeyType: "ssh-ed25519"},
		{ID: "SshKnownHosts-3", Host: "[ssh.example.com]:443", KeyType: "ssh-ed25519"},
	}

	require.Len(t, filterSshKnownHosts(knownHosts, nil, "", ""), 3)

	// The host filter matches the whole host but ignores case, because Octopus
	// compares hosts case-insensitively.
	exact := filterSshKnownHosts(knownHosts, nil, "git.example.com", "")
	require.Len(t, exact, 1)
	require.Equal(t, "SshKnownHosts-1", exact[0].ID)

	caseInsensitive := filterSshKnownHosts(knownHosts, nil, "GIT.EXAMPLE.COM ARCHIVE", "")
	require.Len(t, caseInsensitive, 1)
	require.Equal(t, "SshKnownHosts-2", caseInsensitive[0].ID)

	// The partial name is a substring of the host, brackets and port included.
	partial := filterSshKnownHosts(knownHosts, nil, "", "example")
	require.Len(t, partial, 3)

	bracketed := filterSshKnownHosts(knownHosts, nil, "", "[ssh.")
	require.Len(t, bracketed, 1)
	require.Equal(t, "SshKnownHosts-3", bracketed[0].ID)

	byID := filterSshKnownHosts(knownHosts, []string{"SshKnownHosts-2", "SshKnownHosts-99"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "SshKnownHosts-2", byID[0].ID)

	require.Empty(t, filterSshKnownHosts(knownHosts, nil, "missing", ""))
}

func TestPageSshKnownHosts(t *testing.T) {
	knownHosts := []*sshKnownHost{
		{ID: "SshKnownHosts-1"},
		{ID: "SshKnownHosts-2"},
		{ID: "SshKnownHosts-3"},
	}

	require.Len(t, pageSshKnownHosts(knownHosts, 0, 0), 3)
	require.Len(t, pageSshKnownHosts(knownHosts, 1, 0), 2)
	require.Len(t, pageSshKnownHosts(knownHosts, 0, 2), 2)
	require.Len(t, pageSshKnownHosts(knownHosts, 2, 2), 1)
	require.Empty(t, pageSshKnownHosts(knownHosts, 5, 2))
}

func testAccCheckSSHKnownHostExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		knownHost, err := getSshKnownHost(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving SSH known host: %s", err)
		}

		if knownHost == nil {
			return fmt.Errorf("no SSH known host with the ID %s", rs.Primary.ID)
		}

		return nil
	}
}

// A known host is addressed by ID alone, so the absence of one particular key
// for a host is established by searching what the instance holds for that host.
func testAccCheckSSHKnownHostAbsentWithPublicKey(host string, publicKey string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		knownHosts, err := listSshKnownHosts(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving SSH known hosts: %s", err)
		}

		for _, knownHost := range knownHosts {
			if knownHost.Host == host && knownHost.PublicKey == publicKey {
				return fmt.Errorf("the SSH known host %s (%s) should have been deleted", host, knownHost.ID)
			}
		}

		return nil
	}
}

func testAccSSHKnownHostConfig(resourceID string, host string, keyType string, publicKey string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_ssh_known_host" "%[1]s" {
  host       = "%[2]s"
  key_type   = "%[3]s"
  public_key = "%[4]s"
}
`, resourceID, host, keyType, publicKey)
}

// The second resource names the key the first one registered, so Octopus
// answers with the known host it already holds. depends_on keeps the two
// creations ordered, which makes the adoption deterministic rather than a race
// between them.
func testAccSSHKnownHostDuplicateConfig(name string, host string, publicKey string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_ssh_known_host" "%[1]s_first" {
  host       = "%[2]s"
  key_type   = "ssh-ed25519"
  public_key = "%[3]s"
}

resource "octopusdeploy_ssh_known_host" "%[1]s_second" {
  host       = "%[2]s"
  key_type   = "ssh-ed25519"
  public_key = "%[3]s"

  depends_on = [octopusdeploy_ssh_known_host.%[1]s_first]
}
`, name, host, publicKey)
}
