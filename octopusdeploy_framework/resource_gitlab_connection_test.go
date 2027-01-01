package octopusdeploy_framework

import (
	"fmt"
	"os"
	"testing"

	internaltest "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/test"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Octopus checks a GitLab connection's read token against GitLab whenever it is
// created or changed, so these tests need a real token. They are skipped unless
// OCTOPUS_TEST_GITLAB_TOKEN holds a GitLab access token with the read_api
// scope. OCTOPUS_TEST_GITLAB_URL names the GitLab instance and defaults to
// https://gitlab.com/. The Octopus Server must have the gitlab-integration
// feature toggle enabled.
func gitLabConnectionTestSettings(t *testing.T) (string, string) {
	token := os.Getenv("OCTOPUS_TEST_GITLAB_TOKEN")
	internaltest.SkipWithout(t, internaltest.ServiceGitLab, token != "",
		"OCTOPUS_TEST_GITLAB_TOKEN is not set; GitLab connections need a real GitLab read token")
	baseURL := os.Getenv("OCTOPUS_TEST_GITLAB_URL")
	if baseURL == "" {
		baseURL = "https://gitlab.com/"
	}
	return baseURL, token
}

func TestAccGitLabConnection(t *testing.T) {
	t.Parallel()
	baseURL, token := gitLabConnectionTestSettings(t)

	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_gitlab_connection." + localName
	dataSourceName := "data.octopusdeploy_gitlab_connections." + localName

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitLabConnectionCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGitLabConnectionConfig(localName, localName+" first", baseURL, token, true, "[octopusdeploy_space."+localName+".id]", false),
				Check: resource.ComposeTestCheckFunc(
					testAccGitLabConnectionInOctopus(resourceName, localName+" first", true, false),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "display_name", localName+" first"),
					resource.TestCheckResourceAttr(resourceName, "base_url", baseURL),
					resource.TestCheckResourceAttr(resourceName, "is_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "available_to_all_spaces", "false"),
					resource.TestCheckResourceAttr(resourceName, "available_to_platform_hub", "false"),
					resource.TestCheckResourceAttr(resourceName, "available_to_space_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "available_to_space_ids.*", "octopusdeploy_space."+localName, "id"),
					resource.TestCheckResourceAttrSet(resourceName, "read_token_scopes.#"),
				),
			},
			{
				Config: testAccGitLabConnectionConfig(localName, localName+" second", baseURL, token, false, "[]", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccGitLabConnectionInOctopus(resourceName, localName+" second", false, true),
					resource.TestCheckResourceAttr(resourceName, "display_name", localName+" second"),
					resource.TestCheckResourceAttr(resourceName, "is_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "available_to_space_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "available_to_platform_hub", "true"),
				),
			},
			{
				Config: testAccGitLabConnectionConfig(localName, localName+" second", baseURL, token, false, "[]", true) +
					testAccGitLabConnectionsDataSourceConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "gitlab_connections.#", "1"),
					resource.TestCheckResourceAttrPair(dataSourceName, "gitlab_connections.0.id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "gitlab_connections.0.display_name", localName+" second"),
					resource.TestCheckResourceAttr(dataSourceName, "gitlab_connections.0.is_enabled", "false"),
					resource.TestCheckResourceAttr(dataSourceName, "gitlab_connections.0.available_to_platform_hub", "true"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"application_secret", "read_token", "base_url"},
			},
		},
	})
}

func testAccGitLabConnectionConfig(localName, displayName, baseURL, token string, enabled bool, spaceIDs string, platformHub bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}

resource "octopusdeploy_gitlab_connection" "%[1]s" {
  display_name              = "%[2]s"
  base_url                  = "%[3]s"
  application_id            = "terraform-acceptance-test"
  application_secret        = "not-a-real-secret"
  read_token                = "%[4]s"
  is_enabled                = %[5]t
  available_to_space_ids    = %[6]s
  available_to_platform_hub = %[7]t
}
`, localName, displayName, baseURL, token, enabled, spaceIDs, platformHub)
}

func testAccGitLabConnectionsDataSourceConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_gitlab_connections" "%[1]s" {
  ids = [octopusdeploy_gitlab_connection.%[1]s.id]
}
`, localName)
}

func testAccGitLabConnectionInOctopus(resourceName, displayName string, enabled bool, platformHub bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", resourceName)
		}
		connection, err := getGitLabConnection(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("unable to load GitLab connection %s: %w", rs.Primary.ID, err)
		}
		if connection.DisplayName != displayName || connection.IsEnabled != enabled {
			return fmt.Errorf("Octopus has display name %q and enabled %t, want %q and %t", connection.DisplayName, connection.IsEnabled, displayName, enabled)
		}
		if connection.Scope == nil || connection.Scope.AvailableToPlatformHub != platformHub {
			return fmt.Errorf("Octopus has scope %+v, want Platform Hub access %t", connection.Scope, platformHub)
		}
		return nil
	}
}

func testAccGitLabConnectionCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_gitlab_connection" {
			continue
		}
		if _, err := getGitLabConnection(octoClient, rs.Primary.ID); err == nil {
			return fmt.Errorf("GitLab connection %s still exists", rs.Primary.ID)
		} else if !isAPINotFound(err) {
			return fmt.Errorf("error checking GitLab connection %s was deleted: %w", rs.Primary.ID, err)
		}
	}
	return nil
}
