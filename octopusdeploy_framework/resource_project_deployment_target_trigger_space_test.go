package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const targetTriggerResourceName = "octopusdeploy_project_deployment_target_trigger.test"

type targetTriggerSpaceTest struct {
	project   string
	name      string
	omitSpace bool
	arguments string
}

// config names the space on every resource and leaves the provider on its own.
func (c targetTriggerSpaceTest) config(space *TestSpace) string {
	config := ""
	for _, project := range []string{"first", "second"} {
		config += fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s" {
  space_id         = %[2]q
  name             = "%[1]s"
  lifecycle_id     = %[3]q
  project_group_id = %[4]q
}

resource "octopusdeploy_environment" "%[1]s" {
  space_id = %[2]q
  name     = "%[1]s"
}
`, project, space.ID, space.LifecycleID, space.ProjectGroupID)
	}

	spaceID := fmt.Sprintf("space_id   = %q", space.ID)
	if c.omitSpace {
		spaceID = ""
	}
	if c.name == "" {
		c.name = "trigger"
	}
	return config + fmt.Sprintf(`
resource "octopusdeploy_project_deployment_target_trigger" "test" {
  %s
  name       = %q
  project_id = octopusdeploy_project.%s.id
  %s
}
`, spaceID, c.name, c.project, c.arguments)
}

func testAccCheckTargetTrigger(space *TestSpace, check func(*triggers.ProjectTrigger, *filters.DeploymentTargetFilter) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		trigger, err := triggers.GetById(space.Client, space.ID, s.RootModule().Resources[targetTriggerResourceName].Primary.ID)
		if err != nil {
			return err
		}
		return check(trigger, trigger.Filter.(*filters.DeploymentTargetFilter))
	}
}

func expectTargetTriggerAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(targetTriggerResourceName, action),
	}}
}

// The provider stays on the default space while the trigger names another one.
func TestAccProjectDeploymentTargetTriggerInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	created := targetTriggerSpaceTest{project: "first", arguments: `event_groups = ["Machine"]`}
	updated := targetTriggerSpaceTest{project: "first", name: "renamed", arguments: `
  event_categories = ["MachineUnhealthy"]
  roles            = ["web"]
  environment_ids  = [octopusdeploy_environment.first.id]
  should_redeploy  = true`}
	moved := targetTriggerSpaceTest{project: "second", arguments: `event_groups = ["Machine"]`}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			// The test framework refreshes and plans after every step, which is
			// where a read in the wrong space fails.
			{
				Config: created.config(space),
				Check:  resource.TestCheckResourceAttr(targetTriggerResourceName, "space_id", space.ID),
			},
			{
				Config:           updated.config(space),
				ConfigPlanChecks: expectTargetTriggerAction(plancheck.ResourceActionUpdate),
				Check: testAccCheckTargetTrigger(space, func(trigger *triggers.ProjectTrigger, filter *filters.DeploymentTargetFilter) error {
					if trigger.Name != "renamed" || !trigger.Action.(*actions.AutoDeployAction).ShouldRedeploy ||
						len(filter.EventGroups) != 0 || len(filter.EventCategories) != 1 || len(filter.Roles) != 1 || len(filter.Environments) != 1 {
						return fmt.Errorf("the update did not reach Octopus: %+v, %+v", trigger, filter)
					}
					return nil
				}),
			},
			{
				ResourceName:      targetTriggerResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[targetTriggerResourceName].Primary.ID, nil
				},
			},
			{
				ResourceName:  targetTriggerResourceName,
				ImportState:   true,
				ImportStateId: space.ID + ":",
				ExpectError:   regexp.MustCompile("incorrect import identifier"),
			},
			// Octopus refuses to move a trigger to another project.
			{
				Config:           moved.config(space),
				ConfigPlanChecks: expectTargetTriggerAction(plancheck.ResourceActionReplace),
				Check:            resource.TestCheckResourceAttrPair(targetTriggerResourceName, "project_id", "octopusdeploy_project.second", "id"),
			},
			// Deleted behind Terraform's back: plan a new one instead of failing.
			{
				PreConfig: func() {
					if err := triggers.DeleteById(space.Client, space.ID, onlyTrigger(t, space).GetID()); err != nil {
						t.Fatal(err)
					}
				},
				Config:           moved.config(space),
				ConfigPlanChecks: expectTargetTriggerAction(plancheck.ResourceActionCreate),
			},
		},
	})
}

// Leaving space_id out uses the space of the provider, and must reach an empty plan.
func TestAccProjectDeploymentTargetTriggerWithoutSpaceID(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	omitted := targetTriggerSpaceTest{project: "first", omitSpace: true, arguments: `event_groups = ["Machine"]`}
	named := targetTriggerSpaceTest{project: "first", arguments: `event_groups = ["Machine"]`}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			{
				Config: providerSpaceConfig(space.ID) + omitted.config(space),
				Check:  resource.TestCheckResourceAttr(targetTriggerResourceName, "space_id", space.ID),
			},
			{
				Config:           providerSpaceConfig(space.ID) + named.config(space),
				ConfigPlanChecks: expectTargetTriggerAction(plancheck.ResourceActionNoop),
			},
		},
	})
}

// Octopus keeps the filters as sets: it answers them in its own order, once each.
func TestAccProjectDeploymentTargetTriggerFilterValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(arguments string) string {
		return targetTriggerSpaceTest{project: "first", name: "  padded  ", arguments: arguments}.config(space)
	}
	unordered := config(`
  event_groups     = ["MachineHealthChanged", "Machine", "MachineCritical"]
  event_categories = ["MachineUnhealthy", "MachineAdded", "MachineAdded"]
  roles            = ["web", "db", "WEB"]
  environment_ids  = [octopusdeploy_environment.second.id, lower(octopusdeploy_environment.first.id)]`)
	refused := func(arguments, message string) resource.TestStep {
		return resource.TestStep{Config: config(arguments), ExpectError: regexp.MustCompile(message)}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			{
				Config: unordered,
				Check: testAccCheckTargetTrigger(space, func(trigger *triggers.ProjectTrigger, filter *filters.DeploymentTargetFilter) error {
					if trigger.Name != "padded" || len(filter.EventGroups) != 3 || len(filter.EventCategories) != 2 || len(filter.Roles) != 2 || len(filter.Environments) != 2 {
						return fmt.Errorf("unexpected trigger %q with %+v", trigger.Name, filter)
					}
					return nil
				}),
			},
			refused(`event_groups = ["Nope"]`, `expected\s+event_groups\s+to\s+be\s+one\s+of`),
			refused(`event_categories = ["Nope"]`, `expected\s+event_categories\s+to\s+be\s+one\s+of`),
			refused("event_groups = [\"Machine\"]\n  roles = [\"\"]", `to\s+not\s+be\s+an\s+empty\s+string`),
			refused("event_groups = [\"Machine\"]\n  environment_ids = [\"\"]", `to\s+not\s+be\s+an\s+empty\s+string`),
			refused(`roles = ["changed"]`, `at\s+least\s+one\s+event\s+group\s+or\s+event\s+category`),
			// Octopus refuses this one, which must not reach the state. Only Octopus knows
			// which environments exist, so the plan cannot refuse it first.
			refused("event_groups = [\"Machine\"]\n  environment_ids = [\"Environments-999999\"]", `Octopus API error`),
			{Config: unordered, ConfigPlanChecks: expectTargetTriggerAction(plancheck.ResourceActionNoop)},
		},
	})
}

// The resource has no attribute for these, so an update must leave them alone.
func TestAccProjectDeploymentTargetTriggerUpdateKeepsWhatItDoesNotManage(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			{Config: targetTriggerSpaceTest{project: "first", arguments: `event_groups = ["Machine"]`}.config(space)},
			{
				PreConfig: func() {
					trigger := onlyTrigger(t, space)
					trigger.IsDisabled, trigger.Description = true, "set in Octopus"
					if _, err := triggers.Update(space.Client, trigger); err != nil {
						t.Fatal(err)
					}
				},
				Config: targetTriggerSpaceTest{project: "first", name: "renamed", arguments: `event_groups = ["Machine"]`}.config(space),
				Check: testAccCheckTargetTrigger(space, func(trigger *triggers.ProjectTrigger, _ *filters.DeploymentTargetFilter) error {
					if trigger.Name != "renamed" || !trigger.IsDisabled || trigger.Description != "set in Octopus" {
						return fmt.Errorf("unexpected name %q, disabled %t, description %q", trigger.Name, trigger.IsDisabled, trigger.Description)
					}
					return nil
				}),
			},
		},
	})
}

func TestAccProjectDeploymentTargetTriggerImportRefusesAnotherKindOfTrigger(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := targetTriggerSpaceTest{project: "first", arguments: `event_groups = ["Machine"]`}.config(space) + fmt.Sprintf(`
resource "octopusdeploy_project_scheduled_trigger" "other" {
  space_id   = %q
  name       = "scheduled"
  project_id = octopusdeploy_project.first.id

  deploy_latest_release_action {
    source_environment_id      = octopusdeploy_environment.first.id
    destination_environment_id = octopusdeploy_environment.second.id
    should_redeploy            = true
  }

  cron_expression_schedule {
    cron_expression = "0 0 06 * * Mon-Fri"
  }
}
`, space.ID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			{Config: config},
			{
				ResourceName: targetTriggerResourceName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources["octopusdeploy_project_scheduled_trigger.other"].Primary.ID, nil
				},
				ExpectError: regexp.MustCompile("is not a deployment target trigger"),
			},
		},
	})
}

func onlyTrigger(t *testing.T, space *TestSpace) *triggers.ProjectTrigger {
	t.Helper()
	held, err := triggers.GetAll(space.Client, space.ID)
	if err != nil || len(held) != 1 {
		t.Fatalf("expected one trigger, got %d: %v", len(held), err)
	}
	return held[0]
}
