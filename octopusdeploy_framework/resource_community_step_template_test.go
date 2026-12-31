package octopusdeploy_framework

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tasks"
	internaltest "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/test"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestAccOctopusCommunityStepTemplate(t *testing.T) {
	requireCommunityLibrary(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_community_step_template." + localName
	website := "https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf"
	website2 := "https://library.octopus.com/step-templates/6042d737-5902-0729-ae57-8b6650a299da"

	resource.Test(t, resource.TestCase{
		CheckDestroy: func(s *terraform.State) error { return testCommunityStepTemplateDestroy(s) },
		PreCheck: func() {
			TestAccPreCheck(t)
			forceCommunityStepTemplateRefresh()
		},
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testCommunityStepTemplate(website, localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(prefix, "id"),
					resource.TestCheckResourceAttrSet(prefix, "community_action_template_id"),
					resource.TestCheckResourceAttrWith(prefix, "community_action_template_id", func(value string) error {
						fmt.Fprintf(os.Stderr, "Community Action Template ID: %s\n", value)
						return nil
					}),
				),
			},
			{
				Config: testCommunityStepTemplate(website2, localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(prefix, "id"),
					resource.TestCheckResourceAttrSet(prefix, "community_action_template_id"),
				),
			},
		},
	})
}

func testCommunityStepTemplate(website string, name string) string {
	return fmt.Sprintf(`
		data "octopusdeploy_community_step_template" "community_step_template" {
			website = "%s"
		}

		resource "octopusdeploy_community_step_template" "%s" {
			community_action_template_id=data.octopusdeploy_community_step_template.community_step_template.steps[0].id
		}
`,
		website,
		name,
	)
}

// TestAccOctopusCommunityStepTemplateSpaceAndActionType covers the two attributes
// that are not simply read back from the installed step template: the action type,
// which Octopus answers as "Type" on a library entry, and the space, which decides
// where the step template is installed - moving it reinstalls it there, because
// Octopus keeps one installed copy per space.
func TestAccOctopusCommunityStepTemplateSpaceAndActionType(t *testing.T) {
	requireCommunityLibrary(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_community_step_template." + localName
	dataSource := "data.octopusdeploy_community_step_template." + localName
	website := "https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf"

	requireValue := func(message string) func(value string) error {
		return func(value string) error {
			if value == "" {
				return fmt.Errorf("%s", message)
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy: func(s *terraform.State) error { return testCommunityStepTemplateDestroy(s) },
		PreCheck: func() {
			TestAccPreCheck(t)
			forceCommunityStepTemplateRefresh()
		},
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testCommunityStepTemplateInSpace(website, localName, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(dataSource, "steps.0.type", requireValue("the library entry reported no action type")),
					resource.TestCheckResourceAttrWith(prefix, "action_type", requireValue("the installed step template reported no action type")),
				),
			},
			{
				Config: testCommunityStepTemplateInSpace(website, localName, "octopusdeploy_space."+localName+".id"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(prefix, "space_id", "octopusdeploy_space."+localName, "id"),
					resource.TestCheckResourceAttrWith(prefix, "community_action_template_id", func(value string) error {
						if !strings.HasPrefix(value, "CommunityActionTemplates-") {
							return fmt.Errorf("expected an id of the form CommunityActionTemplates-N, got %q", value)
						}
						return nil
					}),
				),
			},
		},
	})
}

// testCommunityStepTemplateInSpace installs the library entry addressed by website
// into the space named by spaceExpression, or into the space the provider is
// configured for when that expression is empty.
func testCommunityStepTemplateInSpace(website string, name string, spaceExpression string) string {
	space := ""
	if spaceExpression != "" {
		space = fmt.Sprintf("space_id = %s", spaceExpression)
	}

	otherSpace := ""
	if spaceExpression != "" {
		otherSpace = fmt.Sprintf(`
		resource "octopusdeploy_space" "%[1]s" {
			name                  = "%[1]s"
			is_default            = false
			is_task_queue_stopped = true
			space_managers_teams  = ["teams-administrators"]
		}
`, name)
	}

	return fmt.Sprintf(`
		%[1]s
		data "octopusdeploy_community_step_template" "%[2]s" {
			website = "%[3]s"
		}

		resource "octopusdeploy_community_step_template" "%[2]s" {
			community_action_template_id = data.octopusdeploy_community_step_template.%[2]s.steps[0].id
			%[4]s
		}
`, otherSpace, name, website, space)
}

// refreshMissingCommunityLibrary waits for the download only once, because a server that can't reach the library makes every
// attempt run into the timeout.
var refreshMissingCommunityLibrary = sync.OnceFunc(forceCommunityStepTemplateRefresh)

// requireCommunityLibrary returns the first entries of the library, and skips the test when the Octopus server has none.
// The server is asked because it does the download: this process may reach the library when Octopus can't.
func requireCommunityLibrary(t *testing.T) []*actions.CommunityActionTemplate {
	t.Helper()
	TestAccPreCheck(t)
	query := actions.CommunityActionTemplatesQuery{Take: 100}
	library, err := octoClient.CommunityActionTemplates.Get(query)
	require.NoError(t, err)
	if len(library.Items) == 0 {
		refreshMissingCommunityLibrary()
		library, err = octoClient.CommunityActionTemplates.Get(query)
		require.NoError(t, err)
	}
	internaltest.SkipWithout(t, internaltest.ServiceCommunityLibrary, len(library.Items) != 0, "the Octopus server could not download the community library")
	return library.Items
}

func forceCommunityStepTemplateRefresh() {
	if octoClient == nil {
		return
	}

	req, err := octoClient.
		Sling().
		Post("/api/tasks").
		BodyJSON(task{
			Name:        "SyncCommunityActionTemplates",
			Description: "Synchronize Community Step Templates",
		}).
		Request()

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error forcing community step template refresh")
	}

	task := tasks.Task{}
	_, err = octoClient.Sling().Do(req, &task, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error executing community step template refresh: %v\n", err)
		return
	}

	fmt.Fprintf(os.Stderr, "Create new task: %s", task.ID)

	// Poll the task status until it is completed
	for i := 0; i < 24; i++ {
		newTask, err := tasks.GetDetails(octoClient, octoClient.GetSpaceID(), task.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting task details: %v\n", err)
			return
		}

		if newTask.Task.State == "Success" || newTask.Task.State == "Failed" || newTask.Task.State == "Canceled" {
			fmt.Fprintf(os.Stderr, "Community step template refresh completed with:%s\n", newTask.Task.State)
			return
		}

		time.Sleep(5 * time.Second)
	}
}

func testCommunityStepTemplateDestroy(s *terraform.State) error {
	if octoClient == nil {
		return fmt.Errorf("octoClient is nil")
	}

	var actionTemplateID string
	var spaceID string

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_community_step_template" {
			continue
		}

		actionTemplateID = rs.Primary.ID
		// The step template lives in the space it was installed into, which is
		// not necessarily the one the client is configured for.
		spaceID = rs.Primary.Attributes["space_id"]
		break
	}
	if actionTemplateID == "" {
		return fmt.Errorf("no octopusdeploy_community_step_template resource found")
	}

	if spaceID == "" {
		spaceID = octoClient.GetSpaceID()
	}

	actionTemplate, err := actiontemplates.GetByID(octoClient, spaceID, actionTemplateID)
	if err == nil {
		if actionTemplate != nil {
			return fmt.Errorf("step template (%s) still exists in %s", actionTemplate.Name, spaceID)
		}
	}

	return nil
}

type task struct {
	Name        string `json:"Name"`
	Description string `json:"Description"`
}
