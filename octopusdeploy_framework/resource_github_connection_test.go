package octopusdeploy_framework

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	internaltest "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/test"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Octopus creates and changes a GitHub connection through the Octopus GitHub
// App, on behalf of the user who owns the API key, so these tests need:
//
//   - an Octopus Server that can use the GitHub App (Octopus Cloud does);
//   - an API key of a user who has authorized the GitHub App in the portal;
//   - OCTOPUS_TEST_GITHUB_INSTALLATION_ID, an installation of the app;
//   - OCTOPUS_TEST_GITHUB_REPOSITORY_IDS, at least two comma-separated numeric
//     IDs of repositories the installation can see and the user administers.
//
// They are skipped otherwise.
func gitHubConnectionTestSettings(t *testing.T) (string, []string) {
	installationID := os.Getenv("OCTOPUS_TEST_GITHUB_INSTALLATION_ID")
	var repositoryIDs []string
	for _, id := range strings.Split(os.Getenv("OCTOPUS_TEST_GITHUB_REPOSITORY_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			repositoryIDs = append(repositoryIDs, id)
		}
	}
	internaltest.SkipWithout(t, internaltest.ServiceGitHubApp, installationID != "" && len(repositoryIDs) >= 2,
		"OCTOPUS_TEST_GITHUB_INSTALLATION_ID and at least two OCTOPUS_TEST_GITHUB_REPOSITORY_IDS must be set")
	return installationID, repositoryIDs
}

func TestAccGitHubConnection(t *testing.T) {
	t.Parallel()
	installationID, repositoryIDs := gitHubConnectionTestSettings(t)
	testAccGitHubConnection(t, "octopusdeploy_github_connection", installationID, repositoryIDs)
}

func TestAccPlatformHubGitHubConnection(t *testing.T) {
	t.Parallel()
	installationID, repositoryIDs := gitHubConnectionTestSettings(t)
	testAccGitHubConnection(t, "octopusdeploy_platform_hub_github_connection", installationID, repositoryIDs)
}

func testAccGitHubConnection(t *testing.T, resourceType string, installationID string, repositoryIDs []string) {
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := resourceType + "." + localName

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitHubConnectionCheckDestroy(resourceType),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGitHubConnectionConfig(resourceType, localName, installationID, repositoryIDs[:1]),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "installation_id", installationID),
					resource.TestCheckResourceAttr(resourceName, "repository_ids.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "repository_ids.*", repositoryIDs[0]),
					resource.TestCheckResourceAttr(resourceName, "status", "Connected"),
					resource.TestCheckResourceAttrSet(resourceName, "account_login"),
				),
			},
			{
				Config: testAccGitHubConnectionConfig(resourceType, localName, installationID, repositoryIDs[:2]),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "repository_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "repository_ids.*", repositoryIDs[1]),
					resource.TestCheckResourceAttr(resourceName, "repositories.#", "2"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})

	// The space-scoped resource imports <space-id>:<id> as well as a bare ID;
	// the Platform Hub resource is system-scoped and has no space to name.
	if resourceType != "octopusdeploy_github_connection" {
		return
	}
	importLocalName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	importResourceName := resourceType + "." + importLocalName
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitHubConnectionCheckDestroy(resourceType),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGitHubConnectionConfig(resourceType, importLocalName, installationID, repositoryIDs[:1]),
			},
			{
				ResourceName:      importResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[importResourceName]
					if !ok {
						return "", fmt.Errorf("not found: %s", importResourceName)
					}
					return rs.Primary.Attributes["space_id"] + ":" + rs.Primary.ID, nil
				},
			},
		},
	})
}

// Octopus parses the installation ID as a 64-bit integer and stores the
// normalized form, so an ID it would rewrite or refuse both have to be refused
// while planning; an apply that got that far would end in an inconsistent
// result, or a 400 that leaves the configuration unreplayable.
func TestAccGitHubConnectionRefusesIDsOctopusNormalizesOrRejects(t *testing.T) {
	t.Parallel()
	_, repositoryIDs := gitHubConnectionTestSettings(t)

	for name, test := range map[string]struct {
		installationID string
		errorText      string
	}{
		"leading zero": {"0" + strings.TrimLeft(repositoryIDs[0], "0"), "has leading zeros"},
		"above int64":  {"99999999999999999999", "out of range"},
	} {
		t.Run(name, func(t *testing.T) {
			localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      testAccGitHubConnectionConfig("octopusdeploy_github_connection", localName, test.installationID, repositoryIDs[:1]),
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(test.errorText)),
				}},
			})
		})
	}
}

func testAccGitHubConnectionConfig(resourceType, localName, installationID string, repositoryIDs []string) string {
	quoted := make([]string, 0, len(repositoryIDs))
	for _, id := range repositoryIDs {
		quoted = append(quoted, fmt.Sprintf("%q", id))
	}
	return fmt.Sprintf(`
resource "%[1]s" "%[2]s" {
  installation_id = "%[3]s"
  repository_ids  = [%[4]s]
}
`, resourceType, localName, installationID, strings.Join(quoted, ", "))
}

func testAccGitHubConnectionCheckDestroy(resourceType string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			api := platformHubGitHubConnectionAPI()
			if resourceType == "octopusdeploy_github_connection" {
				api = spaceGitHubConnectionAPI(rs.Primary.Attributes["space_id"])
			}
			model := schemas.PlatformHubGitHubConnectionResourceModel{}
			model.ID = types.StringValue(rs.Primary.ID)
			found, diags := readGitHubConnection(context.Background(), octoClient, api, &model)
			if diags.HasError() {
				return fmt.Errorf("error checking %s %s was deleted: %v", resourceType, rs.Primary.ID, diags)
			}
			if found {
				return fmt.Errorf("%s %s still exists", resourceType, rs.Primary.ID)
			}
		}
		return nil
	}
}

// The data sources work on any server: one that cannot use the GitHub App
// answers 404 for its connection lists, which the data sources report as no
// connections. Filtering by an ID that cannot exist keeps the result
// independent of any connections the server does have.
func TestAccDataSourceGitHubConnectionsEmpty(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "octopusdeploy_github_connections" "%[1]s" {
  ids = ["GitHubAppConnections-999999"]
}

data "octopusdeploy_platform_hub_github_connections" "%[1]s" {
  ids = ["GitHubAppConnections-999999"]
}
`, localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.octopusdeploy_github_connections."+localName, "github_connections.#", "0"),
					resource.TestCheckResourceAttrSet("data.octopusdeploy_github_connections."+localName, "id"),
					resource.TestCheckResourceAttr("data.octopusdeploy_platform_hub_github_connections."+localName, "github_connections.#", "0"),
				),
			},
		},
	})
}
