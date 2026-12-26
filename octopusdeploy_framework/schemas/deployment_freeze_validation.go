package schemas

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

type daysOfWeekValidator struct{}

func NewDaysOfWeekValidator() daysOfWeekValidator {
	return daysOfWeekValidator{}
}

func (v daysOfWeekValidator) Description(ctx context.Context) string {
	return "validates that days of the week are valid and in correct order (Sunday, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday)"
}

func (v daysOfWeekValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v daysOfWeekValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	validDays := map[string]int{
		"Sunday":    0,
		"Monday":    1,
		"Tuesday":   2,
		"Wednesday": 3,
		"Thursday":  4,
		"Friday":    5,
		"Saturday":  6,
	}

	// A day can be unknown while planning, for example when a variable holds it.
	var days []types.String
	resp.Diagnostics.Append(req.ConfigValue.ElementsAs(ctx, &days, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	previousDay, previousPos := "", -1
	for _, day := range days {
		if day.IsUnknown() {
			continue
		}

		currentDay := day.ValueString()
		currentPos, exists := validDays[currentDay]
		if !exists {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Invalid day of week",
				fmt.Sprintf("'%s' is not a valid day of week. Must be one of: Sunday, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday", currentDay),
			)
			return
		}

		if currentPos <= previousPos {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Invalid day order",
				fmt.Sprintf("Days of the week must be in order (Sunday through Saturday). Found '%s' after '%s'", currentDay, previousDay),
			)
			return
		}
		previousDay, previousPos = currentDay, currentPos
	}
}

// The limits of a recurring schedule. Octopus evaluates every freeze whenever it checks a deployment, so one that it
// cannot evaluate, or only slowly, blocks the deployments of every project.
const (
	maxFreezeOffsetMinutes = 14 * 60
	maxFreezeScheduleYears = 1000
	maxFreezeWindowYears   = 100
	minFreezeStartYear     = 1900
	daysPerYear            = 365.25
)

var dateOfMonth = regexp.MustCompile(`^(?:[1-9]|[12][0-9]|3[01]|L|LW)$`)

type recurringScheduleValidator struct{}

func NewRecurringScheduleValidator() recurringScheduleValidator {
	return recurringScheduleValidator{}
}

func (v recurringScheduleValidator) Description(_ context.Context) string {
	return "validates that the schedule has the attributes of its type and that Octopus can evaluate it"
}

func (v recurringScheduleValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

type recurringScheduleConfiguration struct {
	Type                types.String      `tfsdk:"type"`
	Unit                types.Int64       `tfsdk:"unit"`
	UtcOffsetInMinutes  types.Int64       `tfsdk:"utc_offset_in_minutes"`
	EndType             types.String      `tfsdk:"end_type"`
	EndOnDate           timetypes.RFC3339 `tfsdk:"end_on_date"`
	EndAfterOccurrences types.Int64       `tfsdk:"end_after_occurrences"`
	MonthlyScheduleType types.String      `tfsdk:"monthly_schedule_type"`
	DateOfMonth         types.String      `tfsdk:"date_of_month"`
	DayNumberOfMonth    types.String      `tfsdk:"day_number_of_month"`
	DaysOfWeek          types.List        `tfsdk:"days_of_week"`
	DayOfWeek           types.String      `tfsdk:"day_of_week"`
}

func (v recurringScheduleValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var schedule recurringScheduleConfiguration
	resp.Diagnostics.Append(req.ConfigValue.As(ctx, &schedule, basetypes.ObjectAsOptions{})...)
	var start, end timetypes.RFC3339
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("start"), &start)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("end"), &end)...)
	if resp.Diagnostics.HasError() {
		return
	}

	report := func(name string, title string, detail string) {
		resp.Diagnostics.AddAttributeError(req.Path.AtName(name), title, detail)
	}
	schedule.checkAttributes(report)
	schedule.checkLimits(report)
	if problem := schedule.windowProblem(start, end); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid recurring schedule", problem)
	}
}

// checkAttributes compares the attributes with the type of the schedule. Octopus ignores the ones of another type, and the
// apply then fails because they are missing from its answer. An unknown value is checked during the apply.
func (s recurringScheduleConfiguration) checkAttributes(report func(name string, title string, detail string)) {
	attributes := []struct {
		name  string
		value attr.Value
	}{
		{"days_of_week", s.DaysOfWeek},
		{"monthly_schedule_type", s.MonthlyScheduleType},
		{"date_of_month", s.DateOfMonth},
		{"day_number_of_month", s.DayNumberOfMonth},
		{"day_of_week", s.DayOfWeek},
	}
	allowed := map[string][]string{
		"Daily": {}, "Annually": {}, "Weekly": {"days_of_week"},
		"Monthly": {"monthly_schedule_type", "date_of_month", "day_number_of_month", "day_of_week"},
	}
	required := map[string][]string{"Weekly": {"days_of_week"}, "Monthly": {"monthly_schedule_type"}}[s.Type.ValueString()]
	switch {
	case s.Type.ValueString() != "Monthly":
	case s.MonthlyScheduleType.ValueString() == "DateOfMonth":
		required = append(required, "date_of_month")
	case s.MonthlyScheduleType.ValueString() == "DayOfMonth":
		required = append(required, "day_number_of_month", "day_of_week")
	}

	for _, attribute := range attributes {
		names, known := allowed[s.Type.ValueString()]
		if known && !slices.Contains(names, attribute.name) && !attribute.value.IsNull() && !attribute.value.IsUnknown() {
			report(attribute.name, "Attribute of another schedule type", fmt.Sprintf("A schedule of type %s does not use %s. Remove it.", s.Type.ValueString(), attribute.name))
		}
		if slices.Contains(required, attribute.name) && attribute.value.IsNull() {
			report(attribute.name, "Missing Required Field", fmt.Sprintf("%s must be set for this type of schedule.", attribute.name))
		}
	}

	if s.Type.ValueString() == "Weekly" && !s.DaysOfWeek.IsNull() && !s.DaysOfWeek.IsUnknown() && len(s.DaysOfWeek.Elements()) == 0 {
		report("days_of_week", "Missing Required Field", "A schedule of type Weekly needs at least one day of the week.")
	}
	if date := s.DateOfMonth; !date.IsNull() && !date.IsUnknown() && s.MonthlyScheduleType.ValueString() == "DateOfMonth" && !dateOfMonth.MatchString(date.ValueString()) {
		report("date_of_month", "Invalid date of the month", fmt.Sprintf("date_of_month must be 1 to 31, L for the last day or LW for the last weekday, got: %q.", date.ValueString()))
	}

	// Octopus accepts OnDate without a date, and the freeze then never occurs.
	if s.EndType.ValueString() == "OnDate" && s.EndOnDate.IsNull() {
		report("end_on_date", "Missing Required Field", "end_on_date must be set when end_type is OnDate.")
	}
	if s.EndType.ValueString() == "AfterOccurrences" && s.EndAfterOccurrences.IsNull() {
		report("end_after_occurrences", "Missing Required Field", "end_after_occurrences must be set when end_type is AfterOccurrences.")
	}
}

// checkLimits refuses what Octopus stores while the start is in the future, and can no longer evaluate once it has passed.
func (s recurringScheduleConfiguration) checkLimits(report func(name string, title string, detail string)) {
	const reason = "Octopus evaluates every freeze for each deployment. When it fails, no project can be deployed."
	unit, scheduleType := s.Unit.ValueInt64(), s.Type.ValueString()
	if unit < 1 {
		return
	}

	if limit, limited := map[string]int64{"Daily": 31, "Monthly": 12}[scheduleType]; limited && unit > limit {
		report("unit", "Invalid unit", fmt.Sprintf("Octopus only accepts a unit of up to %d for a schedule of type %s.", limit, scheduleType))
		return
	}
	if date := s.DateOfMonth.ValueString(); scheduleType == "Monthly" && unit == 11 && s.MonthlyScheduleType.ValueString() == "DateOfMonth" && (date == "30" || date == "31") {
		report("unit", "Invalid unit", "With a unit of 11 months this schedule reaches a February, which has no day "+date+", and Octopus can then no longer evaluate it. "+reason)
	}

	days := map[string]float64{"Daily": 1, "Weekly": 7, "Monthly": daysPerYear / 12, "Annually": daysPerYear}[scheduleType]
	years := days * float64(unit) / daysPerYear
	if years > maxFreezeScheduleYears {
		report("unit", "Invalid unit", fmt.Sprintf("The next freeze would be more than %d years later. %s", maxFreezeScheduleYears, reason))
	} else if s.EndType.ValueString() == "AfterOccurrences" && years*float64(s.EndAfterOccurrences.ValueInt64()) > maxFreezeScheduleYears {
		report("end_after_occurrences", "Too many occurrences", fmt.Sprintf("The schedule would run for more than %d years. %s", maxFreezeScheduleYears, reason))
	}
	if date, err := time.Parse(time.RFC3339, s.EndOnDate.ValueString()); err == nil && date.Year() > minFreezeStartYear+maxFreezeScheduleYears {
		report("end_on_date", "Invalid end date", fmt.Sprintf("end_on_date must be before the year %d. Use end_type Never for a schedule without an end. %s", minFreezeStartYear+maxFreezeScheduleYears+1, reason))
	}
}

func (s recurringScheduleConfiguration) windowProblem(start timetypes.RFC3339, end timetypes.RFC3339) string {
	from, err := time.Parse(time.RFC3339, start.ValueString())
	if err != nil {
		return ""
	}
	if from.UTC().Year() < minFreezeStartYear {
		return fmt.Sprintf("The start of a recurring freeze must not be before the year %d, because Octopus counts every occurrence from there for each deployment.", minFreezeStartYear)
	}
	if _, offset := from.Zone(); s.UtcOffsetInMinutes.IsNull() && (offset > maxFreezeOffsetMinutes*60 || offset < -maxFreezeOffsetMinutes*60) {
		return "The schedule uses the UTC offset of start, and Octopus only accepts offsets of up to 14 hours."
	}
	if until, err := time.Parse(time.RFC3339, end.ValueString()); err == nil && until.After(from.AddDate(maxFreezeWindowYears, 0, 0)) {
		return fmt.Sprintf("Each freeze would last more than %d years. end is the end of one freeze. Use end_on_date for the end of the schedule.", maxFreezeWindowYears)
	}
	return ""
}
