package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestFlattenProjectScheduledTriggerForDataSourceReportsOneActionAndOneSchedule(t *testing.T) {
	action := actions.NewDeployLatestReleaseAction("Environments-2", true, []string{"Environments-1"}, "")
	action.Channel = "Channels-5"
	action.Tenants = []string{"Tenants-9"}

	filter := filters.NewOnceDailyScheduledTriggerFilter(
		[]filters.Weekday{filters.Monday, filters.Tuesday},
		time.Date(2026, time.January, 1, 9, 30, 0, 0, time.UTC),
	)
	filter.TimeZone = "UTC"

	trigger := newTestProjectTrigger("ProjectTriggers-1", "overnight", action, filter)
	attributes := flattenProjectScheduledTriggerForDataSource(trigger).Attributes()

	requireTriggerString(t, attributes, "channel_id", "Channels-5")
	requireTriggerStrings(t, attributes, "tenant_ids", []string{"Tenants-9"})
	requireTriggerString(t, attributes, "timezone", "UTC")

	actionAttributes := requireTriggerObject(t, attributes, "deploy_latest_release_action")
	requireTriggerString(t, actionAttributes, "source_environment_id", "Environments-1")
	requireTriggerString(t, actionAttributes, "destination_environment_id", "Environments-2")
	requireTriggerBool(t, actionAttributes, "should_redeploy", true)

	schedule := requireTriggerObject(t, attributes, "once_daily_schedule")
	requireTriggerString(t, schedule, "start_time", "2026-01-01T09:30:00")
	requireTriggerStrings(t, schedule, "days_of_week", []string{"Monday", "Tuesday"})

	// A scheduled trigger has one action and one schedule, so everything the
	// trigger does not use has to be null rather than an empty object.
	for _, name := range []string{"deploy_new_release_action", "run_runbook_action", "continuous_daily_schedule", "days_per_month_schedule", "cron_expression_schedule"} {
		requireTriggerObjectNull(t, attributes, name)
	}
}

func TestFlattenProjectScheduledTriggerForDataSourceReportsARunbookActionOnACronSchedule(t *testing.T) {
	action := actions.NewRunRunbookAction()
	action.Runbook = "Runbooks-4"
	action.Environments = []string{"Environments-2", "Environments-3"}

	filter := filters.NewCronScheduledTriggerFilter("0 3 * * *", "Australia/Sydney")

	trigger := newTestProjectTrigger("ProjectTriggers-2", "runbook on a cron", action, filter)
	attributes := flattenProjectScheduledTriggerForDataSource(trigger).Attributes()

	// A runbook action names no channel, so the channel is null rather than an
	// empty string an author could mistake for the default channel.
	require.True(t, attributes["channel_id"].(types.String).IsNull())
	requireTriggerEmptyList(t, attributes, "tenant_ids")

	actionAttributes := requireTriggerObject(t, attributes, "run_runbook_action")
	requireTriggerString(t, actionAttributes, "runbook_id", "Runbooks-4")
	requireTriggerStrings(t, actionAttributes, "target_environment_ids", []string{"Environments-2", "Environments-3"})

	schedule := requireTriggerObject(t, attributes, "cron_expression_schedule")
	requireTriggerString(t, schedule, "cron_expression", "0 3 * * *")
	requireTriggerString(t, attributes, "timezone", "Australia/Sydney")
}

func TestFlattenProjectScheduledTriggerForDataSourceReportsTheIntervalOfAContinuousSchedule(t *testing.T) {
	action := actions.NewDeployNewReleaseAction("Environments-2", "", &actions.VersionControlReference{GitRef: "refs/heads/main"})

	interval := filters.OnceHourly
	hourInterval := int16(3)
	runAfter := time.Date(2026, time.March, 1, 7, 0, 0, 0, time.UTC)
	runUntil := time.Date(2026, time.March, 1, 17, 30, 0, 0, time.UTC)

	filter := filters.NewContinuousDailyScheduledTriggerFilter([]filters.Weekday{filters.Monday}, "UTC")
	filter.Interval = &interval
	filter.HourInterval = &hourInterval
	filter.RunAfter = &runAfter
	filter.RunUntil = &runUntil

	trigger := newTestProjectTrigger("ProjectTriggers-3", "every few hours", action, filter)
	attributes := flattenProjectScheduledTriggerForDataSource(trigger).Attributes()

	schedule := requireTriggerObject(t, attributes, "continuous_daily_schedule")
	requireTriggerString(t, schedule, "interval", "OnceHourly")
	require.Equal(t, int64(3), schedule["hour_interval"].(types.Int64).ValueInt64())

	// Octopus answers only the count that belongs to the interval in use, so the
	// other is null rather than a zero that would look like a per-minute run.
	require.True(t, schedule["minute_interval"].(types.Int64).IsNull())

	requireTriggerString(t, schedule, "run_after", "2026-03-01T07:00:00")
	requireTriggerString(t, schedule, "run_until", "2026-03-01T17:30:00")
	requireTriggerStrings(t, schedule, "days_of_week", []string{"Monday"})

	gitReference := requireTriggerObject(t, attributes, "deploy_new_release_action")
	requireTriggerString(t, gitReference, "git_reference", "refs/heads/main")
	requireTriggerString(t, gitReference, "destination_environment_id", "Environments-2")
}

// A monthly schedule holds one of two shapes: a date of the month, or a weekday
// with which occurrence of it. The unused half is reported as it arrives, which
// is how an author can tell the two apart.
func TestFlattenProjectScheduledTriggerForDataSourceReportsBothMonthlyShapes(t *testing.T) {
	start := time.Date(2026, time.January, 1, 2, 0, 0, 0, time.UTC)

	byDate := filters.NewDaysPerMonthScheduledTriggerFilter(filters.DateOfMonth, start)
	byDate.DateOfMonth = "15"
	byDateAttributes := flattenProjectScheduledTriggerForDataSource(
		newTestProjectTrigger("ProjectTriggers-4", "monthly by date", actions.NewDeployLatestReleaseAction("Environments-2", false, []string{"Environments-1"}, ""), byDate),
	).Attributes()
	byDateSchedule := requireTriggerObject(t, byDateAttributes, "days_per_month_schedule")
	requireTriggerString(t, byDateSchedule, "monthly_schedule_type", "DateOfMonth")
	requireTriggerString(t, byDateSchedule, "date_of_month", "15")
	requireTriggerString(t, byDateSchedule, "day_number_of_month", "")
	require.True(t, byDateSchedule["day_of_week"].(types.String).IsNull())

	friday := filters.Friday
	byDay := filters.NewDaysPerMonthScheduledTriggerFilter(filters.DayOfMonth, start)
	byDay.Day = &friday
	byDay.DayNumberOfMonth = "2"
	byDayAttributes := flattenProjectScheduledTriggerForDataSource(
		newTestProjectTrigger("ProjectTriggers-5", "monthly by day", actions.NewDeployLatestReleaseAction("Environments-2", false, []string{"Environments-1"}, ""), byDay),
	).Attributes()
	byDaySchedule := requireTriggerObject(t, byDayAttributes, "days_per_month_schedule")
	requireTriggerString(t, byDaySchedule, "monthly_schedule_type", "DayOfMonth")
	requireTriggerString(t, byDaySchedule, "date_of_month", "")
	requireTriggerString(t, byDaySchedule, "day_of_week", "Friday")
	requireTriggerString(t, byDaySchedule, "day_number_of_month", "2")
}

func TestAccDataSourceProjectScheduledTriggers(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	dataSource := fmt.Sprintf("data.octopusdeploy_project_scheduled_triggers.%s_all", resourceID)
	firstTrigger := "octopusdeploy_project_scheduled_trigger." + resourceID + "_first"
	secondTrigger := "octopusdeploy_project_scheduled_trigger." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The project holds one trigger per schedule variant, so the read has to
			// report one schedule for each and leave the other three null.
			{
				Config: testAccProjectScheduledTriggerFixtures(resourceID) + testAccDataSourceProjectScheduledTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(dataSource),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.#", "4"),

					// A trigger that deploys the latest release names the channel it
					// selects the release from and the environment it selects it in.
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.0.id", firstTrigger, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.0.channel_id", "octopusdeploy_channel."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.0.deploy_latest_release_action.source_environment_id", "octopusdeploy_environment."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.0.deploy_latest_release_action.destination_environment_id", "octopusdeploy_environment."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.0.deploy_latest_release_action.should_redeploy", "true"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.0.once_daily_schedule.start_time", "2026-01-01T09:30:00"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.0.once_daily_schedule.days_of_week.#", "2"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.0.once_daily_schedule.days_of_week.0", "Monday"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.0.once_daily_schedule.days_of_week.1", "Tuesday"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.0.timezone", "UTC"),
					testAccCheckScheduledTriggerVariantsNull(dataSource, "project_scheduled_triggers.0", "continuous_daily_schedule", "days_per_month_schedule", "cron_expression_schedule", "deploy_new_release_action", "run_runbook_action"),

					// A runbook trigger has no channel, and its cron expression comes
					// back as written.
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.1.id", secondTrigger, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.1.run_runbook_action.runbook_id", "octopusdeploy_runbook."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "project_scheduled_triggers.1.run_runbook_action.target_environment_ids.0", "octopusdeploy_environment."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.1.cron_expression_schedule.cron_expression", "0 3 * * 0"),
					testAccCheckScheduledTriggerVariantsNull(dataSource, "project_scheduled_triggers.1", "once_daily_schedule", "continuous_daily_schedule", "days_per_month_schedule", "deploy_latest_release_action", "deploy_new_release_action"),

					// A monthly schedule by weekday reports the weekday and which
					// occurrence of it, and no date.
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.2.days_per_month_schedule.monthly_schedule_type", "DayOfMonth"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.2.days_per_month_schedule.day_of_week", "Friday"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.2.days_per_month_schedule.day_number_of_month", "2"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.2.days_per_month_schedule.date_of_month", ""),
					testAccCheckScheduledTriggerVariantsNull(dataSource, "project_scheduled_triggers.2", "once_daily_schedule", "continuous_daily_schedule", "cron_expression_schedule"),

					// A continuous schedule reports the interval it runs on and only
					// the count that belongs to it.
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.3.continuous_daily_schedule.interval", "OnceHourly"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.3.continuous_daily_schedule.hour_interval", "3"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.3.continuous_daily_schedule.run_after", "2026-01-01T07:00:00"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.3.continuous_daily_schedule.run_until", "2026-01-01T17:00:00"),
					resource.TestCheckResourceAttr(dataSource, "project_scheduled_triggers.3.continuous_daily_schedule.days_of_week.#", "3"),
					testAccCheckScheduledTriggerVariantsNull(dataSource, "project_scheduled_triggers.3", "once_daily_schedule", "days_per_month_schedule", "cron_expression_schedule"),
				),
			},
			// The same triggers narrowed by exact name, partial name and id.
			{
				Config: testAccProjectScheduledTriggerFixtures(resourceID) +
					testAccDataSourceProjectScheduledTriggersByNameConfig(resourceID) +
					testAccDataSourceProjectScheduledTriggersByPartialNameConfig(resourceID) +
					testAccDataSourceProjectScheduledTriggersByIDConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_scheduled_triggers.%[1]s_name", resourceID), "project_scheduled_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_project_scheduled_triggers.%[1]s_name", resourceID), "project_scheduled_triggers.0.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_scheduled_triggers.%[1]s_partial", resourceID), "project_scheduled_triggers.#", "4"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_project_scheduled_triggers.%[1]s_id", resourceID), "project_scheduled_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_project_scheduled_triggers.%[1]s_id", resourceID), "project_scheduled_triggers.0.id", firstTrigger, "id"),
				),
			},
		},
	})
}

// testAccCheckScheduledTriggerVariantsNull asserts that the alternatives a
// scheduled trigger does not use are absent from state, which is how a null
// SingleNestedAttribute of a list element is recorded.
func testAccCheckScheduledTriggerVariantsNull(dataSource string, element string, names ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[dataSource]
		if !ok {
			return fmt.Errorf("not found: %s", dataSource)
		}

		for _, name := range names {
			attribute := element + "." + name
			if value, present := rs.Primary.Attributes[attribute]; present && value != "" {
				return fmt.Errorf("%s holds %q, expected null", attribute, value)
			}

			for key := range rs.Primary.Attributes {
				if strings.HasPrefix(key, attribute+".") {
					return fmt.Errorf("%s is not null: it has %s", attribute, key)
				}
			}
		}

		return nil
	}
}

// testAccProjectScheduledTriggerFixtures creates one project with four scheduled
// triggers, one per schedule variant, so every alternative of the data source is
// exercised by one read. The names sort first, second, third, zzz.
func testAccProjectScheduledTriggerFixtures(resourceID string) string {
	return testAccTriggerProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s-env"
}

resource "octopusdeploy_channel" "%[1]s" {
  name       = "%[1]s-channel"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_runbook" "%[1]s" {
  name       = "%[1]s-runbook"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_project_scheduled_trigger" "%[1]s_first" {
  name       = "%[1]s first"
  project_id = octopusdeploy_project.%[1]s.id
  space_id   = octopusdeploy_project.%[1]s.space_id
  channel_id = octopusdeploy_channel.%[1]s.id
  timezone   = "UTC"

  deploy_latest_release_action {
    source_environment_id      = octopusdeploy_environment.%[1]s.id
    destination_environment_id = octopusdeploy_environment.%[1]s.id
    should_redeploy            = true
  }

  once_daily_schedule {
    start_time   = "2026-01-01T09:30:00"
    days_of_week = ["Monday", "Tuesday"]
  }
}

resource "octopusdeploy_project_scheduled_trigger" "%[1]s_second" {
  name       = "%[1]s second"
  project_id = octopusdeploy_project.%[1]s.id
  space_id   = octopusdeploy_project.%[1]s.space_id
  timezone   = "UTC"

  run_runbook_action {
    runbook_id             = octopusdeploy_runbook.%[1]s.id
    target_environment_ids = [octopusdeploy_environment.%[1]s.id]
  }

  cron_expression_schedule {
    cron_expression = "0 3 * * 0"
  }
}

resource "octopusdeploy_project_scheduled_trigger" "%[1]s_third" {
  name       = "%[1]s third"
  project_id = octopusdeploy_project.%[1]s.id
  space_id   = octopusdeploy_project.%[1]s.space_id
  timezone   = "UTC"

  deploy_latest_release_action {
    source_environment_id      = octopusdeploy_environment.%[1]s.id
    destination_environment_id = octopusdeploy_environment.%[1]s.id
  }

  days_per_month_schedule {
    start_time            = "2026-01-01T02:00:00"
    monthly_schedule_type = "DayOfMonth"
    day_of_week           = "Friday"
    day_number_of_month   = "2"
  }
}

resource "octopusdeploy_project_scheduled_trigger" "%[1]s_zzz" {
  name       = "%[1]s zzz"
  project_id = octopusdeploy_project.%[1]s.id
  space_id   = octopusdeploy_project.%[1]s.space_id
  channel_id = octopusdeploy_channel.%[1]s.id
  timezone   = "UTC"

  deploy_latest_release_action {
    source_environment_id      = octopusdeploy_environment.%[1]s.id
    destination_environment_id = octopusdeploy_environment.%[1]s.id
  }

  continuous_daily_schedule {
    interval      = "OnceHourly"
    hour_interval = 3
    run_after     = "2026-01-01T07:00:00"
    run_until     = "2026-01-01T17:00:00"
    days_of_week  = ["Monday", "Wednesday", "Friday"]
  }
}
`, resourceID)
}

func testAccDataSourceProjectScheduledTriggersConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_scheduled_triggers" "%[1]s_all" {
  project_id = octopusdeploy_project.%[1]s.id

  depends_on = [
    octopusdeploy_project_scheduled_trigger.%[1]s_first,
    octopusdeploy_project_scheduled_trigger.%[1]s_second,
    octopusdeploy_project_scheduled_trigger.%[1]s_third,
    octopusdeploy_project_scheduled_trigger.%[1]s_zzz,
  ]
}
`, resourceID)
}

func testAccDataSourceProjectScheduledTriggersByNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_scheduled_triggers" "%[1]s_name" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s second"

  depends_on = [
    octopusdeploy_project_scheduled_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceProjectScheduledTriggersByPartialNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_scheduled_triggers" "%[1]s_partial" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"

  depends_on = [
    octopusdeploy_project_scheduled_trigger.%[1]s_first,
    octopusdeploy_project_scheduled_trigger.%[1]s_second,
    octopusdeploy_project_scheduled_trigger.%[1]s_third,
    octopusdeploy_project_scheduled_trigger.%[1]s_zzz,
  ]
}
`, resourceID)
}

func testAccDataSourceProjectScheduledTriggersByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_project_scheduled_triggers" "%[1]s_id" {
  project_id = octopusdeploy_project.%[1]s.id
  ids        = [octopusdeploy_project_scheduled_trigger.%[1]s_first.id]
}
`, resourceID)
}
