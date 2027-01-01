package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceGcpOpenIDConnectAccounts(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountResourceName := fmt.Sprintf("octopusdeploy_gcp_openid_connect_account.%s", localName)
	nameAttribute := fmt.Sprintf("data.octopusdeploy_gcp_openid_connect_accounts.%s_name", localName)
	partialAttribute := fmt.Sprintf("data.octopusdeploy_gcp_openid_connect_accounts.%s_partial", localName)
	idsAttribute := fmt.Sprintf("data.octopusdeploy_gcp_openid_connect_accounts.%s_ids", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the account by its exact name, which is how the
			// attributes of a resource are matched against it.
			{
				Config: testAccGcpOpenIDConnectAccountConfig(localName, name, "the-audience-this-data-source-reads") +
					testAccDataSourceGcpOpenIDConnectAccountsByNameConfig(localName, name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceGcpOpenIDConnectAccountsID(nameAttribute),
					resource.TestCheckResourceAttr(nameAttribute, "gcp_openid_connect_accounts.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.id", accountResourceName, "id"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.name", accountResourceName, "name"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.space_id", accountResourceName, "space_id"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.audience", accountResourceName, "audience"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.slug", accountResourceName, "slug"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.token_lifetime_seconds", accountResourceName, "token_lifetime_seconds"),
					resource.TestCheckResourceAttrPair(nameAttribute, "gcp_openid_connect_accounts.0.custom_claims.team", accountResourceName, "custom_claims.team"),
					resource.TestCheckResourceAttr(nameAttribute, "gcp_openid_connect_accounts.0.execution_subject_keys.#", "2"),
					resource.TestCheckResourceAttr(nameAttribute, "gcp_openid_connect_accounts.0.health_subject_keys.0", "space"),
				),
			},
			// A partial name that is in no account name returns no accounts, and
			// Octopus keeps the names of the accounts in a space apart without
			// regard to case, so the case of a whole name is part of the filter.
			{
				Config: testAccGcpOpenIDConnectAccountConfig(localName, name, "the-audience-this-data-source-reads") +
					testAccDataSourceGcpOpenIDConnectAccountsByPartialNameConfig(localName, name+"-no-such-suffix") +
					testAccDataSourceGcpOpenIDConnectAccountsByNameConfig(localName, strings.ToUpper(name)),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceGcpOpenIDConnectAccountsID(partialAttribute),
					resource.TestCheckResourceAttr(partialAttribute, "gcp_openid_connect_accounts.#", "0"),
					resource.TestCheckResourceAttr(nameAttribute, "gcp_openid_connect_accounts.#", "0"),
				),
			},
			// The partial name ignores case, accounts are addressed by ID, and an
			// account of another type is not returned among them.
			{
				Config: testAccGcpOpenIDConnectAccountConfig(localName, name, "the-audience-this-data-source-reads") +
					testAccDataSourceGcpOpenIDConnectAccountsByPartialNameConfig(localName, strings.ToUpper(name)) +
					testAccDataSourceGcpOpenIDConnectAccountsByIDConfig(localName) +
					testAccDataSourceUsernamePasswordAccountConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(partialAttribute, "gcp_openid_connect_accounts.#", "1"),
					resource.TestCheckResourceAttrPair(partialAttribute, "gcp_openid_connect_accounts.0.name", accountResourceName, "name"),
					resource.TestCheckResourceAttr(idsAttribute, "gcp_openid_connect_accounts.#", "1"),
					resource.TestCheckResourceAttrPair(idsAttribute, "gcp_openid_connect_accounts.0.id", accountResourceName, "id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceGcpOpenIDConnectAccountsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find GCP OpenID Connect accounts data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("GCP OpenID Connect accounts data source ID not set")
		}

		return nil
	}
}

func testAccDataSourceGcpOpenIDConnectAccountsByNameConfig(localName string, name string) string {
	return fmt.Sprintf(`
data "octopusdeploy_gcp_openid_connect_accounts" "%[1]s_name" {
  name       = "%[2]s"
  depends_on = [octopusdeploy_gcp_openid_connect_account.%[1]s]
}
`, localName, name)
}

func testAccDataSourceGcpOpenIDConnectAccountsByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_gcp_openid_connect_accounts" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_gcp_openid_connect_account.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceGcpOpenIDConnectAccountsByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_gcp_openid_connect_accounts" "%[1]s_ids" {
  ids        = [octopusdeploy_gcp_openid_connect_account.%[1]s.id]
  depends_on = [octopusdeploy_gcp_openid_connect_account.%[1]s]
}
`, localName)
}

// The other account type is created alongside the GCP OpenID Connect account so
// that the data source has to leave it out of what it returns.
func testAccDataSourceUsernamePasswordAccountConfig(localName string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_username_password_account" "%[1]s_other" {
  name     = "%[1]s-username-password"
  username = "octopus"
  password = "not-a-secret-for-this-test"
}
`, localName)
}
