package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestFlattenProjectDeploymentTargetTriggerForDataSourceReportsTheFilterCollections(t *testing.T) {
	trigger := newTestProjectTrigger("ProjectTriggers-1", "target",
		actions.NewAutoDeployAction(true),
		filters.NewDeploymentTargetFilter(
			[]string{"Environments-2", "Environments-3"},
			[]string{"MachineAdded", "MachineUnavailable"},
			[]string{"Machine"},
			[]string{"web"},
		))

	object := flattenProjectDeploymentTargetTriggerForDataSource(trigger)
	attributes := object.Attributes()

	requireTriggerString(t, attributes, "id", "ProjectTriggers-1")
	requireTriggerString(t, attributes, "name", "target")
	requireTriggerString(t, attributes, "project_id", "Projects-1")
	requireTriggerBool(t, attributes, "is_disabled", false)
	requireTriggerBool(t, attributes, "should_redeploy", true)
	requireTriggerStrings(t, attributes, "event_groups", []string{"Machine"})
	requireTriggerStrings(t, attributes, "event_categories", []string{"MachineAdded", "MachineUnavailable"})
	requireTriggerStrings(t, attributes, "roles", []string{"web"})
	requireTriggerStrings(t, attributes, "environment_ids", []string{"Environments-2", "Environments-3"})
}

// A trigger whose filter collections are absent decodes as nil, which must not
// become a null list: an author has to be able to tell "no filter" from "no
// filter reported".
func TestFlattenProjectDeploymentTargetTriggerForDataSourceReportsAbsentFiltersAsEmptyLists(t *testing.T) {
	trigger := newTestProjectTrigger("ProjectTriggers-2", "unfiltered",
		actions.NewAutoDeployAction(false),
		filters.NewDeploymentTargetFilter(nil, nil, nil, nil))

	attributes := flattenProjectDeploymentTargetTriggerForDataSource(trigger).Attributes()

	for _, name := range []string{"event_groups", "event_categories", "roles", "environment_ids"} {
		requireTriggerEmptyList(t, attributes, name)
	}
}

func TestAccDataSourceProjectDeploymentTargetTriggers(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	dataSource := fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%s_all", resourceID)
	firstTrigger := "octopusdeploy_project_deployment_target_trigger." + resourceID + "_first"
	secondTrigger := "octopusdeploy_project_deployment_target_trigger." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The project holds both triggers, in name order, and the one that was
			// configured with filters reports them.
			{
				Config: testAccProjectDeploymentTargetTriggerFixtures(resourceID) + testAccDataSourceProjectDeploymentTargetTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(dataSource),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.#", "2"),
					resource.TestCheckResourceAttrPair(dataSource, "project_deployment_target_triggers.0.id", firstTrigger, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "project_deployment_target_triggers.0.name", firstTrigger, "name"),
					resource.TestCheckResourceAttrPair(dataSource, "project_deployment_target_triggers.0.project_id", firstTrigger, "project_id"),
					// This trigger kind has no description of its own to set, so
					// the data source reports the empty one Octopus holds.
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.description", ""),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.should_redeploy", "true"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.event_groups.#", "1"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.event_groups.0", "Machine"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.event_categories.#", "1"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.event_categories.0", "MachineAdded"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.roles.#", "1"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.0.roles.0", "web"),
					resource.TestCheckResourceAttrPair(dataSource, "project_deployment_target_triggers.0.environment_ids.0", "octopusdeploy_environment."+resourceID, "id"),

					// The trigger that only names an event group is reported with an
					// empty list for each filter it leaves out. Octopus rejects a
					// deployment target trigger that names no event at all, so an
					// entirely unfiltered trigger cannot be created.
					resource.TestCheckResourceAttrPair(dataSource, "project_deployment_target_triggers.1.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.1.should_redeploy", "false"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.1.event_groups.#", "1"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.1.event_categories.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.1.roles.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "project_deployment_target_triggers.1.environment_ids.#", "0"),
				),
			},
			// The same triggers can be narrowed by exact name, by partial name and
			// by id. The exact name filter is the one that distinguishes the two,
			// because a partial name matches both.
			{
				Config: testAccProjectDeploymentTargetTriggerFixtures(resourceID) +
					testAccDataSourceProjectDeploymentTargetTriggersByNameConfig(resourceID) +
					testAccDataSourceProjectDeploymentTargetTriggersByPartialNameConfig(resourceID) +
					testAccDataSourceProjectDeploymentTargetTriggersByIDConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_name", resourceID), "project_deployment_target_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_name", resourceID), "project_deployment_target_triggers.0.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_partial", resourceID), "project_deployment_target_triggers.#", "2"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_id", resourceID), "project_deployment_target_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_id", resourceID), "project_deployment_target_triggers.0.id", firstTrigger, "id"),
				),
			},
			// skip and take page over the name ordered result, so the two one
			// element windows hold different triggers.
			{
				Config: testAccProjectDeploymentTargetTriggerFixtures(resourceID) + testAccDataSourceProjectDeploymentTargetTriggersPagedConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_take", resourceID), "project_deployment_target_triggers.0.id", firstTrigger, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_skip", resourceID), "project_deployment_target_triggers.0.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_deployment_target_triggers.%[1]s_beyond", resourceID), "project_deployment_target_triggers.#", "0"),
				),
			},
		},
	})
}

// testAccProjectDeploymentTargetTriggerFixtures creates a project holding two
// deployment target triggers, one with every filter collection set and one that
// names only an event group. Names sort first then second, which is the order
// the project collection endpoint answers in.
func testAccProjectDeploymentTargetTriggerFixtures(resourceID string) string {
	return testAccTriggerProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s-env"
}

resource "octopusdeploy_project_deployment_target_trigger" "%[1]s_first" {
  name            = "%[1]s first"
  project_id      = octopusdeploy_project.%[1]s.id
  should_redeploy = true

  event_groups     = ["Machine"]
  event_categories = ["MachineAdded"]
  roles            = ["web"]
  environment_ids  = [octopusdeploy_environment.%[1]s.id]
}

resource "octopusdeploy_project_deployment_target_trigger" "%[1]s_second" {
  name         = "%[1]s second"
  project_id   = octopusdeploy_project.%[1]s.id
  event_groups = ["Machine"]
}
`, resourceID)
}

func testAccDataSourceProjectDeploymentTargetTriggersConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_deployment_target_triggers" "%[1]s_all" {
  project_id = octopusdeploy_project.%[1]s.id

  depends_on = [
    octopusdeploy_project_deployment_target_trigger.%[1]s_first,
    octopusdeploy_project_deployment_target_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceProjectDeploymentTargetTriggersByNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_deployment_target_triggers" "%[1]s_name" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s second"

  depends_on = [
    octopusdeploy_project_deployment_target_trigger.%[1]s_first,
    octopusdeploy_project_deployment_target_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceProjectDeploymentTargetTriggersByPartialNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_deployment_target_triggers" "%[1]s_partial" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"

  depends_on = [
    octopusdeploy_project_deployment_target_trigger.%[1]s_first,
    octopusdeploy_project_deployment_target_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceProjectDeploymentTargetTriggersByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_deployment_target_triggers" "%[1]s_id" {
  project_id = octopusdeploy_project.%[1]s.id
  ids        = [octopusdeploy_project_deployment_target_trigger.%[1]s_first.id]
}
`, resourceID)
}

func testAccDataSourceProjectDeploymentTargetTriggersPagedConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_deployment_target_triggers" "%[1]s_take" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  take         = 1

  depends_on = [
    octopusdeploy_project_deployment_target_trigger.%[1]s_first,
    octopusdeploy_project_deployment_target_trigger.%[1]s_second,
  ]
}

data "octopusdeploy_project_deployment_target_triggers" "%[1]s_skip" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 1
  take         = 1

  depends_on = [
    octopusdeploy_project_deployment_target_trigger.%[1]s_first,
    octopusdeploy_project_deployment_target_trigger.%[1]s_second,
  ]
}

data "octopusdeploy_project_deployment_target_triggers" "%[1]s_beyond" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"
  skip         = 5

  depends_on = [
    octopusdeploy_project_deployment_target_trigger.%[1]s_first,
    octopusdeploy_project_deployment_target_trigger.%[1]s_second,
  ]
}
`, resourceID)
}
