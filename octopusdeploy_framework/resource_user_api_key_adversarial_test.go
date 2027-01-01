package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Expiries that match the shape of a UTC timestamp but are not dates Octopus
// can parse used to reach the apply and fail there; they are refused at plan
// now, before any key is generated. A user_id carrying whitespace is refused
// at plan too, instead of being sent to Octopus as a different identifier.
func TestAccUserApiKeyAdversarialValidatesPlan(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	expires := testAccUserApiKeyExpiry(60)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccUserApiKeyConfig(name, "february the thirtieth", "2026-02-30T00:00:00Z", schemas.UserApiKeyActorTypeUser),
				ExpectError: regexp.MustCompile(`valid calendar date`),
			},
			{
				Config:      testAccUserApiKeyConfig(name, "hour ninety nine", "2026-01-01T99:00:00Z", schemas.UserApiKeyActorTypeUser),
				ExpectError: regexp.MustCompile(`valid calendar date`),
			},
			{
				Config:      testAccUserApiKeyConfigWithUserID(name, " Users-1", expires),
				ExpectError: regexp.MustCompile(`must not contain whitespace`),
			},
			{
				Config:      testAccUserApiKeyConfigWithUserID(name, "Users-1 ", expires),
				ExpectError: regexp.MustCompile(`must not contain whitespace`),
			},
		},
	})
}

// Octopus accepts an AiAgent key for an ordinary service account; only Agent
// service accounts are forced to AiAgent. The resource must not refuse the
// combination Octopus accepts.
func TestAccUserApiKeyAdversarialAiAgentOnStandardServiceAccount(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_user_api_key." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccUserApiKeyConfig(name, "agent key", testAccUserApiKeyExpiry(60), schemas.UserApiKeyActorTypeAiAgent),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUserApiKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "actor_type", schemas.UserApiKeyActorTypeAiAgent),
					resource.TestCheckResourceAttr(resourceName, "access_level", "FullAccess"),
				),
			},
		},
	})
}

// A key deleted directly in Octopus is dropped from state on refresh and
// recreated, rather than leaving a plan that reports no changes for a key
// that no longer exists.
func TestAccUserApiKeyAdversarialDeletedOutOfBand(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_user_api_key." + name
	config := testAccUserApiKeyConfig(name, "deleted out of band", testAccUserApiKeyExpiry(60), schemas.UserApiKeyActorTypeUser)

	var userID, firstID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUserApiKeyExists(resourceName),
					func(s *terraform.State) error {
						rs := s.RootModule().Resources[resourceName]
						userID, firstID = rs.Primary.Attributes["user_id"], rs.Primary.ID
						return nil
					},
				),
			},
			{
				PreConfig: func() {
					require.NoError(t, deleteUserApiKey(octoClient, userID, firstID))
				},
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUserApiKeyExists(resourceName),
					func(s *terraform.State) error {
						if id := s.RootModule().Resources[resourceName].Primary.ID; id == firstID {
							return fmt.Errorf("expected a replacement key, still have %s", id)
						}
						return nil
					},
				),
			},
		},
	})
}

// Importing a key under the wrong user must fail loudly: Octopus answers
// with a 400, and treating it as a missing key would recreate the key and
// orphan the original.
func TestAccUserApiKeyAdversarialImportWrongUser(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_user_api_key." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccUserApiKeyConfig(name, "imported under the wrong user", testAccUserApiKeyExpiry(60), schemas.UserApiKeyActorTypeUser),
				Check:  resource.ComposeTestCheckFunc(testAccCheckUserApiKeyExists(resourceName)),
			},
			{
				ResourceName: resourceName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[resourceName]
					if !ok {
						return "", fmt.Errorf("not found: %s", resourceName)
					}
					return fmt.Sprintf("Users-1:%s", rs.Primary.ID), nil
				},
				ExpectError: regexp.MustCompile(`belongs to a different user`),
			},
		},
	})
}

func TestUserApiKeyBelongsToOtherUser(t *testing.T) {
	require.True(t, userApiKeyBelongsToOtherUser(&core.APIError{
		StatusCode: http.StatusBadRequest,
		Errors:     []string{"This ApiKey does not belong to the specified user."},
	}))
	require.False(t, userApiKeyBelongsToOtherUser(&core.APIError{
		StatusCode: http.StatusNotFound,
		Errors:     []string{"This ApiKey does not belong to the specified user."},
	}))
	require.False(t, userApiKeyBelongsToOtherUser(&core.APIError{
		StatusCode: http.StatusBadRequest,
		Errors:     []string{"Please set a date in the future."},
	}))
	require.False(t, userApiKeyBelongsToOtherUser(fmt.Errorf("boom")))
}
