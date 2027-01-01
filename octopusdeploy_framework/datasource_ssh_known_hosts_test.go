package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceSSHKnownHosts(t *testing.T) {
	parallelExclusive(t, "ssh_known_host")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := fmt.Sprintf("octopusdeploy_ssh_known_host.%s", localName)
	hostAttribute := fmt.Sprintf("data.octopusdeploy_ssh_known_hosts.%s_host", localName)
	partialAttribute := fmt.Sprintf("data.octopusdeploy_ssh_known_hosts.%s_partial", localName)
	idsAttribute := fmt.Sprintf("data.octopusdeploy_ssh_known_hosts.%s_ids", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the known host by its exact host, which the
			// provider applies itself because Octopus filters on substrings.
			{
				Config: testAccSSHKnownHostConfig(localName, host, "ssh-ed25519", testAccSSHKnownHostPublicKey) +
					testAccDataSourceSSHKnownHostsByHostConfig(localName, host),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceSSHKnownHostsID(hostAttribute),
					resource.TestCheckResourceAttr(hostAttribute, "ssh_known_hosts.#", "1"),
					resource.TestCheckResourceAttrPair(hostAttribute, "ssh_known_hosts.0.id", resourceName, "id"),
					resource.TestCheckResourceAttrPair(hostAttribute, "ssh_known_hosts.0.host", resourceName, "host"),
					resource.TestCheckResourceAttrPair(hostAttribute, "ssh_known_hosts.0.key_type", resourceName, "key_type"),
					resource.TestCheckResourceAttrPair(hostAttribute, "ssh_known_hosts.0.public_key", resourceName, "public_key"),
				),
			},
			// A partial name that matches nothing returns no known hosts.
			{
				Config: testAccSSHKnownHostConfig(localName, host, "ssh-ed25519", testAccSSHKnownHostPublicKey) +
					testAccDataSourceSSHKnownHostsByPartialNameConfig(localName, host+"-no-such-suffix"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceSSHKnownHostsID(partialAttribute),
					resource.TestCheckResourceAttr(partialAttribute, "ssh_known_hosts.#", "0"),
				),
			},
			// Octopus compares hosts without regard to case, so both the exact
			// host and the partial name match regardless of case, and ids
			// address a known host directly.
			{
				Config: testAccSSHKnownHostConfig(localName, host, "ssh-ed25519", testAccSSHKnownHostPublicKey) +
					testAccDataSourceSSHKnownHostsByHostConfig(localName, strings.ToUpper(host)) +
					testAccDataSourceSSHKnownHostsByPartialNameConfig(localName, strings.ToUpper(host)) +
					testAccDataSourceSSHKnownHostsByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(hostAttribute, "ssh_known_hosts.#", "1"),
					resource.TestCheckResourceAttrPair(hostAttribute, "ssh_known_hosts.0.host", resourceName, "host"),
					resource.TestCheckResourceAttr(partialAttribute, "ssh_known_hosts.#", "1"),
					resource.TestCheckResourceAttrPair(partialAttribute, "ssh_known_hosts.0.host", resourceName, "host"),
					resource.TestCheckResourceAttr(idsAttribute, "ssh_known_hosts.#", "1"),
					resource.TestCheckResourceAttrPair(idsAttribute, "ssh_known_hosts.0.id", resourceName, "id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceSSHKnownHostsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find SSH known hosts data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("SSH known hosts data source ID not set")
		}

		return nil
	}
}

func testAccDataSourceSSHKnownHostsByHostConfig(localName string, host string) string {
	return fmt.Sprintf(`
data "octopusdeploy_ssh_known_hosts" "%[1]s_host" {
  host       = "%[2]s"
  depends_on = [octopusdeploy_ssh_known_host.%[1]s]
}
`, localName, host)
}

func testAccDataSourceSSHKnownHostsByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_ssh_known_hosts" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_ssh_known_host.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceSSHKnownHostsByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_ssh_known_hosts" "%[1]s_ids" {
  ids        = [octopusdeploy_ssh_known_host.%[1]s.id]
  depends_on = [octopusdeploy_ssh_known_host.%[1]s]
}
`, localName)
}
