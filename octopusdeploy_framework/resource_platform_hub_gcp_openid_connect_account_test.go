package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const platformHubGcpOpenIDConnectTestAudience = "//iam.googleapis.com/projects/000000000000/locations/global/workloadIdentityPools/octopus/providers/octopus"

func TestAccPlatformHubGcpOpenIDConnectAccountCreateUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_gcp_openid_connect_account." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	updatedName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Only the required arguments: the lifetime, the subject keys and the
			// claims take the defaults the schema applies.
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_platform_hub_gcp_openid_connect_account" "%s" {
					name     = "%s"
					audience = "%s"
				}`, localName, name, platformHubGcpOpenIDConnectTestAudience),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAccountExists(resourceName, "GoogleCloudOidcAccount"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttrSet(resourceName, "slug"),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", ""),
					resource.TestCheckResourceAttr(resourceName, "audience", platformHubGcpOpenIDConnectTestAudience),
					resource.TestCheckResourceAttr(resourceName, "token_lifetime_seconds", "3600"),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "health_subject_keys.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "account_test_subject_keys.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "custom_claims.%", "0"),
				),
			},
			{
				Config: testPlatformHubGcpOpenIDConnectAccountFullConfig(localName, updatedName, "updated"),
				Check: resource.ComposeTestCheckFunc(
					testPlatformHubAccountExists(resourceName, "GoogleCloudOidcAccount"),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "description", "updated"),
					resource.TestCheckResourceAttr(resourceName, "token_lifetime_seconds", "1800"),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.0", "space"),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.1", "project"),
					resource.TestCheckResourceAttr(resourceName, "health_subject_keys.0", "environment"),
					resource.TestCheckResourceAttr(resourceName, "account_test_subject_keys.0", "account"),
					resource.TestCheckResourceAttr(resourceName, "custom_claims.team", "platform"),
				),
			},
			// Clearing the optional collections sends them empty.
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_platform_hub_gcp_openid_connect_account" "%s" {
					name     = "%s"
					audience = "%s"
				}`, localName, updatedName, platformHubGcpOpenIDConnectTestAudience),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "token_lifetime_seconds", "3600"),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "custom_claims.%", "0"),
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

func TestAccDataSourcePlatformHubGcpOpenIDConnectAccounts(t *testing.T) {
	t.Parallel()
	token := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	firstName := token + " first"
	secondName := token + " second"
	byName := "data.octopusdeploy_platform_hub_gcp_openid_connect_accounts.by_name"
	byPartialName := "data.octopusdeploy_platform_hub_gcp_openid_connect_accounts.by_partial_name"
	byIDs := "data.octopusdeploy_platform_hub_gcp_openid_connect_accounts.by_ids"

	config := testPlatformHubGcpOpenIDConnectAccountFullConfig("first", firstName, "first") +
		testPlatformHubGcpOpenIDConnectAccountFullConfig("second", secondName, "second") +
		fmt.Sprintf(`
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "by_name" {
  name       = "%s"
  depends_on = [octopusdeploy_platform_hub_gcp_openid_connect_account.first, octopusdeploy_platform_hub_gcp_openid_connect_account.second]
}

data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "by_partial_name" {
  partial_name = "%s"
  depends_on   = [octopusdeploy_platform_hub_gcp_openid_connect_account.first, octopusdeploy_platform_hub_gcp_openid_connect_account.second]
}

data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "by_ids" {
  ids = [octopusdeploy_platform_hub_gcp_openid_connect_account.second.id]
}
`, firstName, token)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubGcpOpenIDConnectAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byName, "platform_hub_gcp_openid_connect_accounts.#", "1"),
					resource.TestCheckResourceAttrPair(byName, "platform_hub_gcp_openid_connect_accounts.0.id", "octopusdeploy_platform_hub_gcp_openid_connect_account.first", "id"),
					resource.TestCheckResourceAttrPair(byName, "platform_hub_gcp_openid_connect_accounts.0.slug", "octopusdeploy_platform_hub_gcp_openid_connect_account.first", "slug"),
					resource.TestCheckResourceAttr(byName, "platform_hub_gcp_openid_connect_accounts.0.audience", platformHubGcpOpenIDConnectTestAudience),
					resource.TestCheckResourceAttr(byName, "platform_hub_gcp_openid_connect_accounts.0.token_lifetime_seconds", "1800"),
					resource.TestCheckResourceAttr(byName, "platform_hub_gcp_openid_connect_accounts.0.execution_subject_keys.#", "2"),
					resource.TestCheckResourceAttr(byName, "platform_hub_gcp_openid_connect_accounts.0.custom_claims.team", "platform"),
					resource.TestCheckResourceAttr(byPartialName, "platform_hub_gcp_openid_connect_accounts.#", "2"),
					resource.TestCheckResourceAttr(byIDs, "platform_hub_gcp_openid_connect_accounts.#", "1"),
					resource.TestCheckResourceAttr(byIDs, "platform_hub_gcp_openid_connect_accounts.0.name", secondName),
				),
			},
		},
	})
}

func testPlatformHubGcpOpenIDConnectAccountFullConfig(localName string, name string, description string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_gcp_openid_connect_account" "%s" {
  name                      = "%s"
  description               = "%s"
  audience                  = "%s"
  token_lifetime_seconds    = 1800
  execution_subject_keys    = ["space", "project"]
  health_subject_keys       = ["environment"]
  account_test_subject_keys = ["account"]
  custom_claims = {
    team = "platform"
  }
}
`, localName, name, description, platformHubGcpOpenIDConnectTestAudience)
}

func testPlatformHubGcpOpenIDConnectAccountCheckDestroy(s *terraform.State) error {
	return testPlatformHubAccountCheckDestroy("octopusdeploy_platform_hub_gcp_openid_connect_account")(s)
}
