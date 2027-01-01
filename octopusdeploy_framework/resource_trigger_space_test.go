package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	scheduledTriggerType = "octopusdeploy_project_scheduled_trigger"
	webhookTriggerType   = "octopusdeploy_webhook_trigger"
	builtInTriggerType   = "octopusdeploy_built_in_trigger"
)

// These arguments are enough for a trigger of each kind on the "first" project.
const (
	scheduledTriggerLatestRelease = `
  deploy_latest_release_action {
    source_environment_id      = octopusdeploy_environment.first.id
    destination_environment_id = octopusdeploy_environment.second.id
    should_redeploy            = true
  }`
	scheduledTriggerCron = `
  cron_expression_schedule {
    cron_expression = "0 0 6 * * MON-FRI"
  }`
	scheduledTriggerArguments = `
  name = "trigger"` + scheduledTriggerLatestRelease + scheduledTriggerCron
	webhookTriggerArguments = `
  name   = "trigger"
  secret = "a secret for the webhook"
  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.first.id
    target_environment_ids = [octopusdeploy_environment.first.id]
  }`
	builtInTriggerArguments = `
  channel_id = octopusdeploy_channel.first.id
  release_creation_package = {
    deployment_action = octopusdeploy_process_step.first.name
    package_reference = ""
  }`
)

// triggerSpaceFixtures names the space on every resource and leaves the provider
// on its own.
func triggerSpaceFixtures(space *TestSpace) string {
	config := fmt.Sprintf(`
data "octopusdeploy_feeds" "built_in" {
  space_id  = %q
  feed_type = "BuiltIn"
}
`, space.ID)
	for _, name := range []string{"first", "second"} {
		config += fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  space_id = %[2]q
  name     = "%[1]s"
}

resource "octopusdeploy_tenant" "%[1]s" {
  space_id = %[2]q
  name     = "%[1]s"
}

resource "octopusdeploy_project" "%[1]s" {
  space_id                          = %[2]q
  name                              = "%[1]s"
  lifecycle_id                      = %[3]q
  project_group_id                  = %[4]q
  tenanted_deployment_participation = "TenantedOrUntenanted"
}

resource "octopusdeploy_channel" "%[1]s" {
  space_id   = %[2]q
  name       = "%[1]s"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_runbook" "%[1]s" {
  space_id   = %[2]q
  name       = "%[1]s"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process" "%[1]s" {
  space_id   = %[2]q
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process_step" "%[1]s" {
  space_id   = %[2]q
  process_id = octopusdeploy_process.%[1]s.id
  name       = "deploy"
  type       = "Octopus.TentaclePackage"
  properties = { "Octopus.Action.TargetRoles" = "web" }
  primary_package = {
    package_id           = "package"
    feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
    acquisition_location = "Server"
  }
}
`, name, space.ID, space.LifecycleID, space.ProjectGroupID)
	}
	return config
}

// triggerConfig leaves space_id out when spaceID is empty.
func triggerConfig(space *TestSpace, resourceType, spaceID, arguments string) string {
	if spaceID != "" {
		spaceID = fmt.Sprintf("space_id = %q", spaceID)
	}
	if !strings.Contains(arguments, "project_id") {
		arguments = "project_id = octopusdeploy_project.first.id\n" + arguments
	}
	return triggerSpaceFixtures(space) + fmt.Sprintf(`
resource %q "test" {
  %s
  %s
}
`, resourceType, spaceID, arguments)
}

func expectTriggerAction(resourceType string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(resourceType+".test", action),
	}}
}

func checkOnlyTrigger(t *testing.T, space *TestSpace, check func(*triggers.ProjectTrigger) error) resource.TestCheckFunc {
	return func(*terraform.State) error { return check(onlyTrigger(t, space)) }
}

func runTriggerTest(t *testing.T, space *TestSpace, steps ...resource.TestStep) {
	t.Helper()
	// The test framework refreshes and plans after every step, which is where a
	// trigger that does not reach an empty plan fails.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps:                    steps,
	})
}

// Leaving space_id out uses the space of the provider. Naming that space, in any
// case, changes nothing.
func TestAccTriggerWithoutSpaceID(t *testing.T) {
	t.Parallel()
	for resourceType, arguments := range map[string]string{
		scheduledTriggerType: scheduledTriggerArguments,
		webhookTriggerType:   webhookTriggerArguments,
		builtInTriggerType:   builtInTriggerArguments,
	} {
		t.Run(resourceType, func(t *testing.T) {
			space := NewTestSpace(t)
			provider := providerSpaceConfig(space.ID)

			// A Plugin Framework provider can't plan another spelling as no change.
			otherCase := plancheck.ResourceActionUpdate
			if resourceType == scheduledTriggerType {
				otherCase = plancheck.ResourceActionNoop
			}

			runTriggerTest(t, space,
				resource.TestStep{
					Config: provider + triggerConfig(space, resourceType, "", arguments),
					Check:  resource.TestCheckResourceAttr(resourceType+".test", "space_id", space.ID),
				},
				resource.TestStep{
					Config:           provider + triggerConfig(space, resourceType, space.ID, arguments),
					ConfigPlanChecks: expectTriggerAction(resourceType, plancheck.ResourceActionNoop),
				},
				resource.TestStep{
					Config:           provider + triggerConfig(space, resourceType, strings.ToLower(space.ID), arguments),
					ConfigPlanChecks: expectTriggerAction(resourceType, otherCase),
				},
				resource.TestStep{
					Config:           provider + triggerConfig(space, resourceType, "", arguments),
					ConfigPlanChecks: expectTriggerAction(resourceType, plancheck.ResourceActionNoop),
				},
			)
		})
	}
}

// The provider stays on the default space while the trigger names another one.
func TestAccTriggerInAnotherSpace(t *testing.T) {
	t.Parallel()
	for resourceType, arguments := range map[string]string{
		scheduledTriggerType: scheduledTriggerArguments,
		webhookTriggerType:   webhookTriggerArguments,
		builtInTriggerType:   builtInTriggerArguments,
	} {
		t.Run(resourceType, func(t *testing.T) {
			space := NewTestSpace(t)
			name := resourceType + ".test"
			config := triggerConfig(space, resourceType, space.ID, arguments)
			idAttribute := "id"
			var ignored []string
			switch resourceType {
			case webhookTriggerType:
				ignored = []string{"secret"} // Octopus never returns it
			case builtInTriggerType:
				idAttribute = "project_id"
			}

			runTriggerTest(t, space,
				resource.TestStep{
					Config: config,
					Check:  resource.TestCheckResourceAttr(name, "space_id", space.ID),
				},
				resource.TestStep{
					ResourceName:                         name,
					ImportState:                          true,
					ImportStateVerify:                    true,
					ImportStateVerifyIdentifierAttribute: idAttribute,
					ImportStateVerifyIgnore:              ignored,
					ImportStateIdFunc: func(s *terraform.State) (string, error) {
						return space.ID + ":" + s.RootModule().Resources[name].Primary.Attributes[idAttribute], nil
					},
				},
				resource.TestStep{
					ResourceName:  name,
					ImportState:   true,
					ImportStateId: space.ID + ":",
					ExpectError:   regexp.MustCompile("(?i)incorrect import identifier"),
				},
				// Octopus can't move a trigger to another project.
				resource.TestStep{
					Config: triggerConfig(space, resourceType, space.ID,
						"project_id = octopusdeploy_project.second.id\n"+strings.NewReplacer(
							"octopusdeploy_runbook.first", "octopusdeploy_runbook.second",
							"octopusdeploy_channel.first", "octopusdeploy_channel.second",
							"octopusdeploy_process_step.first", "octopusdeploy_process_step.second",
						).Replace(arguments)),
					ConfigPlanChecks: expectTriggerAction(resourceType, plancheck.ResourceActionReplace),
					Check:            resource.TestCheckResourceAttrPair(name, "project_id", "octopusdeploy_project.second", "id"),
				},
				resource.TestStep{
					Config: config,
				},
				// Deleted behind Terraform's back: plan a new one instead of failing.
				resource.TestStep{
					PreConfig:        func() { removeTriggerThroughAPI(t, space, resourceType) },
					Config:           config,
					ConfigPlanChecks: expectTriggerAction(resourceType, plancheck.ResourceActionCreate),
				},
			)
		})
	}
}

func removeTriggerThroughAPI(t *testing.T, space *TestSpace, resourceType string) {
	t.Helper()
	if resourceType != builtInTriggerType {
		if err := triggers.DeleteById(space.Client, space.ID, onlyTrigger(t, space).GetID()); err != nil {
			t.Fatal(err)
		}
		return
	}

	project, err := projects.GetByName(space.Client, space.ID, "first")
	if err != nil {
		t.Fatal(err)
	}
	project.AutoCreateRelease = false
	project.ReleaseCreationStrategy = &projects.ReleaseCreationStrategy{}
	if _, err := projects.Update(space.Client, project); err != nil {
		t.Fatal(err)
	}
}

// Changing only the space replaces the trigger. The project of the plan belongs to
// the old space, so the plan is not applied.
func TestAccTriggerSpaceChangeIsPlannedAsReplacement(t *testing.T) {
	t.Parallel()
	for resourceType, arguments := range map[string]string{
		scheduledTriggerType: scheduledTriggerArguments,
		webhookTriggerType:   webhookTriggerArguments,
		builtInTriggerType:   builtInTriggerArguments,
	} {
		t.Run(resourceType, func(t *testing.T) {
			space := NewTestSpace(t)
			runTriggerTest(t, space,
				resource.TestStep{Config: triggerConfig(space, resourceType, space.ID, arguments)},
				resource.TestStep{
					Config:             triggerConfig(space, resourceType, "Spaces-1", arguments),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
					ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceType+".test", plancheck.ResourceActionReplace),
					}},
				},
			)
		})
	}
}

func scheduledTriggerWith(space *TestSpace, name, extra, action, schedule string) string {
	return triggerConfig(space, scheduledTriggerType, space.ID, fmt.Sprintf("name = %q\n%s\n%s\n%s", name, extra, action, schedule))
}

func checkScheduledDays(t *testing.T, space *TestSpace, expected string) resource.TestCheckFunc {
	return checkOnlyTrigger(t, space, func(trigger *triggers.ProjectTrigger) error {
		var days []filters.Weekday
		switch filter := trigger.Filter.(type) {
		case *filters.OnceDailyScheduledTriggerFilter:
			days = filter.Days
		case *filters.ContinuousDailyScheduledTriggerFilter:
			days = filter.Days
		}
		if actual := fmt.Sprint(days); actual != expected {
			return fmt.Errorf("Octopus holds the days %s, expected %s", actual, expected)
		}
		return nil
	})
}

// Octopus answers days in the order of the week, times to the millisecond, and
// intervals only when the schedule uses them. None of that may show as a change.
func TestAccProjectScheduledTriggerScheduleValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(schedule string) string {
		return scheduledTriggerWith(space, "trigger", "", scheduledTriggerLatestRelease, schedule)
	}
	days := func(days string) string {
		return config(fmt.Sprintf(`
  once_daily_schedule {
    start_time   = "2026-01-01T09:00:00"
    days_of_week = %s
  }`, days))
	}
	refused := func(config, message string) resource.TestStep {
		return resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}

	runTriggerTest(t, space,
		resource.TestStep{Config: days(`["Wednesday", "Monday", "Sunday"]`), Check: checkScheduledDays(t, space, "[Sunday Monday Wednesday]")},
		// Octopus adds the days up as flags: Monday twice was stored as Tuesday.
		resource.TestStep{Config: days(`["Monday", "Monday"]`), Check: checkScheduledDays(t, space, "[Monday]")},
		resource.TestStep{Config: days(`["friday"]`), Check: checkScheduledDays(t, space, "[Friday]")},
		// A misspelled day was stored as Sunday.
		refused(days(`["Mondya"]`), `expected\s+"?days_of_week"?`),
		refused(days(`[]`), `Not\s+enough\s+list\s+items`),
		resource.TestStep{Config: config(`
  continuous_daily_schedule {
    interval        = "oncehourly"
    hour_interval   = 2
    minute_interval = 5
    run_after       = "2026-01-01T09:00:00.1234567"
    run_until       = "2026-01-01T17:00:00"
    days_of_week    = ["Tuesday", "Monday"]
  }`), Check: checkScheduledDays(t, space, "[Monday Tuesday]")},
		resource.TestStep{Config: config(`
  days_per_month_schedule {
    start_time            = "2026-01-01T09:00:00"
    monthly_schedule_type = "dateofmonth"
    date_of_month         = "L"
  }`)},
		// An invalid time was stored as midnight on 1 January 0001.
		refused(config(`
  days_per_month_schedule {
    start_time            = "09:00"
    monthly_schedule_type = "DateOfMonth"
    date_of_month         = "1"
  }`), `date\s+and\s+time\s+without\s+a\s+time\s+zone`),
		refused(config(""), `one\s+of`),
		refused(config(scheduledTriggerCron+`
  once_daily_schedule {
    start_time   = "2026-01-01T09:00:00"
    days_of_week = ["Monday"]
  }`), `only\s+one\s+of`),
		refused(scheduledTriggerWith(space, "trigger", "", "", scheduledTriggerCron), `one\s+of`),
		resource.TestStep{Config: config(scheduledTriggerCron)},
	)
}

func TestAccProjectScheduledTriggerValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	lowerCaseAction := `
  deploy_latest_release_action {
    source_environment_id      = lower(octopusdeploy_environment.first.id)
    destination_environment_id = lower(octopusdeploy_environment.second.id)
  }`
	config := func(name, extra, action string) string {
		return scheduledTriggerWith(space, name, extra, action, scheduledTriggerCron)
	}
	checkText := func(name, description string) resource.TestCheckFunc {
		return checkOnlyTrigger(t, space, func(trigger *triggers.ProjectTrigger) error {
			if trigger.Name != name || trigger.Description != description {
				return fmt.Errorf("Octopus holds %q with the description %q", trigger.Name, trigger.Description)
			}
			return nil
		})
	}

	runTriggerTest(t, space,
		// Octopus trims both, and keeps the tenants as a set that ignores case.
		resource.TestStep{
			Config: config("  padded  ", `
  description = "  text  "
  tenant_ids = [
    octopusdeploy_tenant.second.id,
    lower(octopusdeploy_tenant.first.id),
    octopusdeploy_tenant.first.id,
  ]
  channel_id = lower(octopusdeploy_channel.first.id)`, lowerCaseAction),
			Check: checkText("padded", "text"),
		},
		// Octopus kept the description when the request left it out.
		resource.TestStep{Config: config("padded", "", scheduledTriggerLatestRelease), Check: checkText("padded", "")},
		resource.TestStep{
			Config:      config("trigger", `tenant_ids = [""]`, scheduledTriggerLatestRelease),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`to\s+not\s+be\s+an\s+empty\s+string`),
		},
		// Octopus refuses this one, which must not reach the state. Only Octopus knows
		// which channels exist, so the plan cannot refuse it first.
		resource.TestStep{
			Config:      config("refused", "channel_id = \"Channels-999999\"", scheduledTriggerLatestRelease),
			ExpectError: regexp.MustCompile("Octopus API error"),
		},
		resource.TestStep{
			Config:   config("padded", "", scheduledTriggerLatestRelease),
			PlanOnly: true,
			Check:    checkText("padded", ""),
		},
		resource.TestStep{
			RefreshState: true,
			Check:        resource.TestCheckResourceAttr(scheduledTriggerType+".test", "name", "padded"),
		},
	)
}

// The same collection holds every kind of trigger, so an import can name another one.
func TestAccTriggerImportOfAnotherKind(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := triggerConfig(space, webhookTriggerType, space.ID, webhookTriggerArguments) + fmt.Sprintf(`
resource %q "test" {
  space_id   = %q
  project_id = octopusdeploy_project.first.id
  %s
}
`, scheduledTriggerType, space.ID, strings.Replace(scheduledTriggerArguments, `"trigger"`, `"scheduled"`, 1))
	importOf := func(resourceType, otherType string) resource.TestStep {
		return resource.TestStep{
			ResourceName: resourceType + ".test",
			ImportState:  true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return space.ID + ":" + s.RootModule().Resources[otherType+".test"].Primary.ID, nil
			},
			ExpectError: regexp.MustCompile("(?i)trigger"),
		}
	}

	runTriggerTest(t, space,
		resource.TestStep{Config: config},
		importOf(scheduledTriggerType, webhookTriggerType),
		importOf(webhookTriggerType, scheduledTriggerType),
	)
}

func TestAccWebhookTriggerValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(name, extra, environments string) string {
		return triggerConfig(space, webhookTriggerType, space.ID, fmt.Sprintf(`
  name       = %q
  project_id = lower(octopusdeploy_project.first.id)
  secret     = "a secret for the webhook"
  %s
  run_runbook_action = {
    runbook_id             = lower(octopusdeploy_runbook.first.id)
    target_environment_ids = %s
  }`, name, extra, environments))
	}
	checkText := func(name, description string) resource.TestCheckFunc {
		return checkOnlyTrigger(t, space, func(trigger *triggers.ProjectTrigger) error {
			if trigger.Name != name || trigger.Description != description {
				return fmt.Errorf("Octopus holds %q with the description %q", trigger.Name, trigger.Description)
			}
			return nil
		})
	}
	environments := `[octopusdeploy_environment.second.id, lower(octopusdeploy_environment.first.id), octopusdeploy_environment.first.id]`

	runTriggerTest(t, space,
		resource.TestStep{
			Config: config("  padded  ", `
  description = "  text  "
  tenant_ids  = [octopusdeploy_tenant.second.id, octopusdeploy_tenant.first.id, octopusdeploy_tenant.first.id]`, environments),
			Check: checkText("padded", "text"),
		},
		resource.TestStep{Config: config("padded", "", environments), Check: checkText("padded", "")},
		resource.TestStep{
			Config:      config("padded", `tenant_ids = [""]`, environments),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("Invalid Attribute Value"),
		},
		resource.TestStep{
			Config:      config("padded", "", `[null]`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("(?i)null"),
		},
		resource.TestStep{Config: config("padded", "", environments), PlanOnly: true},
	)
}

// package_reference can be left out, and Octopus accepts IDs in any case.
func TestAccBuiltInTriggerValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	runTriggerTest(t, space,
		resource.TestStep{
			Config: triggerConfig(space, builtInTriggerType, space.ID, `
  channel_id = lower(octopusdeploy_channel.first.id)
  release_creation_package = {
    deployment_action = octopusdeploy_process_step.first.name
  }`),
			Check: resource.TestCheckNoResourceAttr(builtInTriggerType+".test", "release_creation_package.package_reference"),
		},
	)
}

func TestAccGitTriggerAcceptsIDsInAnotherCase(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := gitTriggerSpaceTest{project: "first", slug: "run"}.config(space)
	config = strings.NewReplacer(
		fmt.Sprintf("space_id = %q # trigger", space.ID), fmt.Sprintf("space_id = %q", strings.ToLower(space.ID)),
		"project_id  = octopusdeploy_project.first.id", "project_id  = lower(octopusdeploy_project.first.id)",
		"channel_id  = octopusdeploy_channel.first.id", "channel_id  = lower(octopusdeploy_channel.first.id)",
	).Replace(config)
	if strings.Count(config, "lower(") != 2 {
		t.Fatal("the fixture no longer has the lines this test changes")
	}
	runTriggerTest(t, space, resource.TestStep{Config: config})
}

// The client library does not know the values of prompted runbook variables, and
// Octopus clears them when an update leaves them out.
func TestAccTriggerUpdateKeepsRunbookFormValues(t *testing.T) {
	t.Parallel()
	scheduled := `
  name = "trigger"
  run_runbook_action {
    runbook_id             = octopusdeploy_runbook.first.id
    target_environment_ids = [octopusdeploy_environment.first.id]
  }` + scheduledTriggerCron

	for resourceType, arguments := range map[string]string{
		scheduledTriggerType: scheduled,
		webhookTriggerType:   webhookTriggerArguments,
	} {
		t.Run(resourceType, func(t *testing.T) {
			space := NewTestSpace(t)
			const template = "/api/{spaceId}/projecttriggers/{id}"

			runTriggerTest(t, space,
				resource.TestStep{Config: triggerConfig(space, resourceType, space.ID, arguments)},
				resource.TestStep{
					PreConfig: func() {
						id := onlyTrigger(t, space).GetID()
						stored, err := newclient.GetByID[map[string]any](space.Client, template, space.ID, id)
						if err != nil {
							t.Fatal(err)
						}
						(*stored)["Action"].(map[string]any)["FormValues"] = map[string]string{"variable": "kept"}
						if _, err := newclient.Update[map[string]any](space.Client, template, space.ID, id, stored); err != nil {
							t.Fatal(err)
						}
					},
					Config:           triggerConfig(space, resourceType, space.ID, arguments+"\n  is_disabled = true"),
					ConfigPlanChecks: expectTriggerAction(resourceType, plancheck.ResourceActionUpdate),
					Check: func(*terraform.State) error {
						trigger := onlyTrigger(t, space)
						if _, isRunbook := trigger.Action.(*actions.RunRunbookAction); !isRunbook || !trigger.IsDisabled {
							return fmt.Errorf("the update did not reach Octopus: %+v", trigger)
						}
						stored, err := newclient.GetByID[map[string]any](space.Client, template, space.ID, trigger.GetID())
						if err != nil {
							return err
						}
						values, err := json.Marshal((*stored)["Action"].(map[string]any)["FormValues"])
						if err != nil {
							return err
						}
						if string(values) != `{"variable":"kept"}` {
							return fmt.Errorf("the update changed the form values to %s", values)
						}
						return nil
					},
				},
			)
		})
	}
}
