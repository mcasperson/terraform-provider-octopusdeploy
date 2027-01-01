package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceUserApiKeys(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	purpose := "the " + localName + " automation key"
	expires := testAccUserApiKeyExpiry(60)
	resourceName := fmt.Sprintf("octopusdeploy_user_api_key.%s", localName)
	byPurpose := fmt.Sprintf("data.octopusdeploy_user_api_keys.%s_purpose", localName)
	byPartialName := fmt.Sprintf("data.octopusdeploy_user_api_keys.%s_partial", localName)
	byIDs := fmt.Sprintf("data.octopusdeploy_user_api_keys.%s_ids", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the key by its whole purpose, which the
			// provider applies itself because Octopus filters on substrings.
			{
				Config: testAccUserApiKeyConfig(localName, purpose, expires, "User") +
					testAccDataSourceUserApiKeysByPurposeConfig(localName, purpose),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceUserApiKeysID(byPurpose),
					resource.TestCheckResourceAttr(byPurpose, "user_api_keys.#", "1"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.id", resourceName, "id"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.user_id", resourceName, "user_id"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.purpose", resourceName, "purpose"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.expires", resourceName, "expires"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.actor_type", resourceName, "actor_type"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.access_level", resourceName, "access_level"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.created", resourceName, "created"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.hint", resourceName, "hint"),
					// The value of a key is never reported, so a data
					// source cannot name it.
					resource.TestCheckNoResourceAttr(byPurpose, "user_api_keys.0.api_key"),
				),
			},
			// A purpose that is only part of the one the key carries is a
			// partial name, and a whole purpose that nothing carries
			// answers with no keys at all.
			{
				Config: testAccUserApiKeyConfig(localName, purpose, expires, "User") +
					testAccDataSourceUserApiKeysByPartialNameConfig(localName, localName) +
					testAccDataSourceUserApiKeysByPurposeConfig(localName, purpose+" that nothing carries"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byPartialName, "user_api_keys.#", "1"),
					resource.TestCheckResourceAttrPair(byPartialName, "user_api_keys.0.id", resourceName, "id"),
					resource.TestCheckResourceAttr(byPurpose, "user_api_keys.#", "0"),
				),
			},
			// Purposes are compared without regard to case, so the whole
			// purpose matches however it is written, and ids address a key
			// directly.
			{
				Config: testAccUserApiKeyConfig(localName, purpose, expires, "User") +
					testAccDataSourceUserApiKeysByPurposeConfig(localName, strings.ToUpper(purpose)) +
					testAccDataSourceUserApiKeysByPartialNameConfig(localName, strings.ToUpper(localName)) +
					testAccDataSourceUserApiKeysByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byPurpose, "user_api_keys.#", "1"),
					resource.TestCheckResourceAttrPair(byPurpose, "user_api_keys.0.purpose", resourceName, "purpose"),
					resource.TestCheckResourceAttr(byIDs, "user_api_keys.#", "1"),
					resource.TestCheckResourceAttrPair(byIDs, "user_api_keys.0.id", resourceName, "id"),
				),
			},
		},
	})
}

// A key is addressed through the user it belongs to, so the user is what the
// data source needs before it can answer with anything.
func TestAccDataSourceUserApiKeysRequiresAUser(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccDataSourceUserApiKeysWithoutUserConfig(localName),
				ExpectError: regexp.MustCompile(`argument\s+"user_id"\s+is\s+required`),
			},
		},
	})
}

func testAccCheckDataSourceUserApiKeysID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find user API keys data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("user API keys data source ID not set")
		}

		return nil
	}
}

func testAccDataSourceUserApiKeysByPurposeConfig(localName string, purpose string) string {
	return fmt.Sprintf(`
data "octopusdeploy_user_api_keys" "%[1]s_purpose" {
  user_id    = octopusdeploy_user.%[1]s.id
  purpose    = "%[2]s"
  depends_on = [octopusdeploy_user_api_key.%[1]s]
}
`, localName, purpose)
}

func testAccDataSourceUserApiKeysByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_user_api_keys" "%[1]s_partial" {
  user_id      = octopusdeploy_user.%[1]s.id
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_user_api_key.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceUserApiKeysByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_user_api_keys" "%[1]s_ids" {
  user_id    = octopusdeploy_user.%[1]s.id
  ids        = [octopusdeploy_user_api_key.%[1]s.id]
  depends_on = [octopusdeploy_user_api_key.%[1]s]
}
`, localName)
}

func testAccDataSourceUserApiKeysWithoutUserConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_user_api_keys" "%[1]s_no_user" {
  purpose = "nothing to match"
}
`, localName)
}
