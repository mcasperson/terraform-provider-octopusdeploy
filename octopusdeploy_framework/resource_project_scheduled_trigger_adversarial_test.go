package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccOctopusDeployProjectScheduledTriggerRefusesAtPlan(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	deps := testAccProjectScheduledTriggerDependencies(space.ID, "lc", "lc", "pg", "pg", "pr", "pr", "desc", "env", "env", "desc")

	cases := []struct {
		name  string
		extra string
		err   string
	}{
		{"invalid cron", "cron_expression_schedule {\n\t\t\tcron_expression = \"not-a-cron\"\n\t\t}", `has 1 fields`},
		{"feb 30 cron", "cron_expression_schedule {\n\t\t\tcron_expression = \"0 0 30 2 *\"\n\t\t}", `February has no day 30`},
		{"bad timezone", "cron_expression_schedule {\n\t\t\tcron_expression = \"0 0 6 * * MON-FRI\"\n\t\t}\n\t\ttimezone = \"Not/AZone\"", `known timezone`},
		{"continuous OnceDaily", "continuous_daily_schedule {\n\t\t\tinterval = \"OnceDaily\"\n\t\t\trun_after = \"2024-01-01T08:00:00\"\n\t\t\trun_until = \"2024-01-01T18:00:00\"\n\t\t\tdays_of_week = [\"Monday\"]\n\t\t}", `expected interval to be one of`},
		{"hour interval zero", "continuous_daily_schedule {\n\t\t\tinterval = \"OnceHourly\"\n\t\t\thour_interval = 0\n\t\t\trun_after = \"2024-01-01T08:00:00\"\n\t\t\trun_until = \"2024-01-01T18:00:00\"\n\t\t\tdays_of_week = [\"Monday\"]\n\t\t}", `hour_interval.*at least 1`},
		{"minute interval zero", "continuous_daily_schedule {\n\t\t\tinterval = \"OnceEveryMinute\"\n\t\t\tminute_interval = 0\n\t\t\trun_after = \"2024-01-01T08:00:00\"\n\t\t\trun_until = \"2024-01-01T18:00:00\"\n\t\t\tdays_of_week = [\"Monday\"]\n\t\t}", `minute_interval.*at least 1`},
		{"reversed window", "continuous_daily_schedule {\n\t\t\tinterval = \"OnceHourly\"\n\t\t\thour_interval = 2\n\t\t\trun_after = \"2024-01-01T18:00:00\"\n\t\t\trun_until = \"2024-01-01T08:00:00\"\n\t\t\tdays_of_week = [\"Monday\"]\n\t\t}", `run_after.*must be before`},
		{"date_of_month 32", "days_per_month_schedule {\n\t\t\tstart_time = \"2024-01-01T08:00:00\"\n\t\t\tmonthly_schedule_type = \"DateOfMonth\"\n\t\t\tdate_of_month = \"32\"\n\t\t}", `date_of_month.*1 to 31`},
		{"date_of_month missing", "days_per_month_schedule {\n\t\t\tstart_time = \"2024-01-01T08:00:00\"\n\t\t\tmonthly_schedule_type = \"DateOfMonth\"\n\t\t}", `date_of_month is required`},
		{"day_number 9", "days_per_month_schedule {\n\t\t\tstart_time = \"2024-01-01T08:00:00\"\n\t\t\tmonthly_schedule_type = \"DayOfMonth\"\n\t\t\tday_number_of_month = \"9\"\n\t\t\tday_of_week = \"Monday\"\n\t\t}", `day_number_of_month.*1 to 4`},
		{"day_number missing", "days_per_month_schedule {\n\t\t\tstart_time = \"2024-01-01T08:00:00\"\n\t\t\tmonthly_schedule_type = \"DayOfMonth\"\n\t\t\tday_of_week = \"Monday\"\n\t\t}", `day_number_of_month is required`},
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for _, tc := range cases {
		steps = append(steps, resource.TestStep{
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(tc.err),
			Config: deps + fmt.Sprintf(`
resource "octopusdeploy_project_scheduled_trigger" "%s" {
	name        = "AdvProbe"
	space_id    = "%s"
	project_id  = octopusdeploy_project.pr.id
	deploy_latest_release_action {
		source_environment_id      = octopusdeploy_environment.env.id
		destination_environment_id = octopusdeploy_environment.env.id
	}
	%s
}`, localName, space.ID, tc.extra),
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}
