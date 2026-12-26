package schemas

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestRecurringScheduleProblems(t *testing.T) {
	type configuration = recurringScheduleConfiguration
	text, number := types.StringValue, types.Int64Value
	days, _ := types.ListValueFrom(t.Context(), types.StringType, []string{"Monday"})
	noDays, _ := types.ListValueFrom(t.Context(), types.StringType, []string{})
	const start, end = "2030-03-03T22:00:00Z", "2030-03-03T23:00:00Z"

	for name, test := range map[string]struct {
		schedule   configuration
		start, end string
		want       string
	}{
		"daily":                    {configuration{Type: text("Daily"), Unit: number(31)}, start, end, ""},
		"daily unit":               {configuration{Type: text("Daily"), Unit: number(32)}, start, end, "unit"},
		"monthly unit":             {configuration{Type: text("Monthly"), Unit: number(13), MonthlyScheduleType: text("DateOfMonth"), DateOfMonth: text("1")}, start, end, "unit"},
		"reaches February 30":      {configuration{Type: text("Monthly"), Unit: number(11), MonthlyScheduleType: text("DateOfMonth"), DateOfMonth: text("30")}, start, end, "unit"},
		"reaches February 28":      {configuration{Type: text("Monthly"), Unit: number(11), MonthlyScheduleType: text("DateOfMonth"), DateOfMonth: text("28")}, start, end, ""},
		"weekly unit":              {configuration{Type: text("Weekly"), Unit: number(60000), DaysOfWeek: days}, start, end, "unit"},
		"annual unit":              {configuration{Type: text("Annually"), Unit: number(1000)}, start, end, ""},
		"annual unit too long":     {configuration{Type: text("Annually"), Unit: number(1001)}, start, end, "unit"},
		"occurrences":              {configuration{Type: text("Daily"), Unit: number(1), EndType: text("AfterOccurrences"), EndAfterOccurrences: number(365000)}, start, end, ""},
		"too many occurrences":     {configuration{Type: text("Daily"), Unit: number(1), EndType: text("AfterOccurrences"), EndAfterOccurrences: number(5000000)}, start, end, "end_after_occurrences"},
		"unused occurrences":       {configuration{Type: text("Daily"), Unit: number(1), EndType: text("Never"), EndAfterOccurrences: number(5000000)}, start, end, ""},
		"end of time":              {configuration{Type: text("Daily"), Unit: number(1), EndType: text("OnDate"), EndOnDate: timetypes.NewRFC3339ValueMust("9999-12-31T23:59:59Z")}, start, end, "end_on_date"},
		"no end date":              {configuration{Type: text("Daily"), Unit: number(1), EndType: text("OnDate")}, start, end, "end_on_date"},
		"no occurrences":           {configuration{Type: text("Daily"), Unit: number(1), EndType: text("AfterOccurrences")}, start, end, "end_after_occurrences"},
		"days of a daily freeze":   {configuration{Type: text("Daily"), Unit: number(1), DaysOfWeek: days}, start, end, "days_of_week"},
		"date of a weekly freeze":  {configuration{Type: text("Weekly"), Unit: number(1), DaysOfWeek: days, DateOfMonth: text("1")}, start, end, "date_of_month"},
		"day of an annual freeze":  {configuration{Type: text("Annually"), Unit: number(1), DayOfWeek: text("Monday")}, start, end, "day_of_week"},
		"no days":                  {configuration{Type: text("Weekly"), Unit: number(1)}, start, end, "days_of_week"},
		"empty days":               {configuration{Type: text("Weekly"), Unit: number(1), DaysOfWeek: noDays}, start, end, "days_of_week"},
		"no monthly type":          {configuration{Type: text("Monthly"), Unit: number(1)}, start, end, "monthly_schedule_type"},
		"no day":                   {configuration{Type: text("Monthly"), Unit: number(1), MonthlyScheduleType: text("DayOfMonth")}, start, end, "day_number_of_month day_of_week"},
		"cron text":                {configuration{Type: text("Monthly"), Unit: number(1), MonthlyScheduleType: text("DateOfMonth"), DateOfMonth: text("*")}, start, end, "date_of_month"},
		"blank date":               {configuration{Type: text("Monthly"), Unit: number(1), MonthlyScheduleType: text("DateOfMonth"), DateOfMonth: text("")}, start, end, "date_of_month"},
		"last weekday":             {configuration{Type: text("Monthly"), Unit: number(1), MonthlyScheduleType: text("DateOfMonth"), DateOfMonth: text("LW")}, start, end, ""},
		"unknown type":             {configuration{Type: types.StringUnknown(), Unit: number(50), DaysOfWeek: days}, start, end, ""},
		"unknown monthly type":     {configuration{Type: text("Monthly"), Unit: number(1), MonthlyScheduleType: types.StringUnknown()}, start, end, ""},
		"unknown days":             {configuration{Type: text("Weekly"), Unit: number(1), DaysOfWeek: types.ListUnknown(types.StringType)}, start, end, ""},
		"first year":               {configuration{Type: text("Daily"), Unit: number(1)}, "0001-01-01T00:00:00Z", "0001-01-02T00:00:00Z", "window"},
		"window of a century":      {configuration{Type: text("Daily"), Unit: number(1)}, start, "2131-01-01T00:00:00Z", "window"},
		"offset of start":          {configuration{Type: text("Daily"), Unit: number(1)}, "2030-03-03T22:00:00+14:30", "2030-03-04T22:00:00+14:30", "window"},
		"offset of start not used": {configuration{Type: text("Daily"), Unit: number(1), UtcOffsetInMinutes: number(0)}, "2030-03-03T22:00:00+14:30", "2030-03-04T22:00:00+14:30", ""},
	} {
		t.Run(name, func(t *testing.T) {
			var problems []string
			report := func(name string, _ string, _ string) { problems = append(problems, name) }
			test.schedule.checkAttributes(report)
			test.schedule.checkLimits(report)
			if test.schedule.windowProblem(timetypes.NewRFC3339ValueMust(test.start), timetypes.NewRFC3339ValueMust(test.end)) != "" {
				problems = append(problems, "window")
			}
			require.Equal(t, test.want, strings.Join(problems, " "))
		})
	}
}
