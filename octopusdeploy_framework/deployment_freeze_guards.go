package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deploymentfreezes"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var deploymentFreezeID = regexp.MustCompile(`^(?i:deploymentfreezes)-\d+$`)

// deploymentFreezeSchedule adds the next occurrence, which go-octopusdeploy leaves out.
type deploymentFreezeSchedule struct {
	deploymentfreezes.RecurringSchedule
	// StartDate is the start of the current or next freeze, written in the UTC offset of the schedule. It is null when there is none.
	StartDate *time.Time `json:"StartDate,omitempty"`
}

type deploymentFreezeDocument struct {
	deploymentfreezes.DeploymentFreeze
	RecurringSchedule *deploymentFreezeSchedule `json:"RecurringSchedule,omitempty"`
}

// offset is the UTC offset Octopus holds, in minutes. UserUtcOffsetInMinutes is always answered as 0, so it is read from
// the next occurrence. A schedule that has ended does not have one.
func (s *deploymentFreezeSchedule) offset() (int, bool) {
	switch {
	case s == nil:
		return 0, false
	case s.UserUtcOffsetInMinutes != 0:
		return s.UserUtcOffsetInMinutes, true
	case s.StartDate == nil:
		return 0, false
	}
	_, seconds := s.StartDate.Zone()
	return seconds / 60, true
}

func deploymentFreezePath(id string) string {
	return "/api/deploymentfreezes/" + url.PathEscape(id)
}

// getDeploymentFreeze reads a freeze with the offset of its schedule, so that it can be written back unchanged.
func getDeploymentFreeze(octopus *client.Client, id string) (*deploymentFreezeDocument, error) {
	freeze, err := newclient.Get[deploymentFreezeDocument](octopus.HttpSession(), deploymentFreezePath(id))
	if err != nil {
		return nil, err
	}
	if offset, known := freeze.RecurringSchedule.offset(); known {
		freeze.RecurringSchedule.UserUtcOffsetInMinutes = offset
	}
	return freeze, nil
}

func addDeploymentFreeze(octopus *client.Client, freeze *deploymentFreezeDocument) (*deploymentFreezeDocument, error) {
	return newclient.Post[deploymentFreezeDocument](octopus.HttpSession(), "/api/deploymentfreezes", freeze)
}

// updateDeploymentFreeze writes a freeze. Octopus only takes the UTC offset of the schedule from a write that changes the
// start or the end, and otherwise resets it to 0, which can move the freeze to another day. Such a write is therefore sent
// twice, first with an end that is one second later. When the second one fails, the next plan shows that end.
//
// The times are sent in UTC. A server in another time zone converts any other form to its own zone, and then shifts the
// schedule by it. This also corrects a freeze that another client wrote like that.
func updateDeploymentFreeze(octopus *client.Client, held *deploymentFreezeDocument, freeze *deploymentFreezeDocument) (*deploymentFreezeDocument, error) {
	request := *freeze
	if freeze.Start != nil && freeze.End != nil {
		request.Start, request.End = utcTime(*freeze.Start), utcTime(*freeze.End)
	}
	if freeze.RecurringSchedule != nil {
		schedule := *freeze.RecurringSchedule
		schedule.StartDate = nil
		request.RecurringSchedule = &schedule

		if schedule.UserUtcOffsetInMinutes != 0 && sameInstant(held.Start, request.Start) && sameInstant(held.End, request.End) {
			moved := request
			end := request.End.Add(time.Second)
			moved.End = &end
			if _, err := newclient.Put[deploymentFreezeDocument](octopus.HttpSession(), deploymentFreezePath(freeze.ID), &moved); err != nil {
				return nil, err
			}
		}
	}
	return newclient.Put[deploymentFreezeDocument](octopus.HttpSession(), deploymentFreezePath(freeze.ID), &request)
}

// sameInstant compares in milliseconds, because Octopus answers no more than that.
func sameInstant(one *time.Time, other *time.Time) bool {
	return one != nil && other != nil && one.UnixMilli() == other.UnixMilli()
}

// isUnusableDeploymentFreeze tells whether Octopus holds the freeze but fails to work out when it occurs.
func isUnusableDeploymentFreeze(err error) bool {
	if err == nil {
		return false
	}
	return slices.ContainsFunc([]string{
		"Value to add was out of range",
		"un-representable DateTime",
		"must be between year 0 and 10,000",
		"February 30 and 31 don't exist",
	}, func(text string) bool { return strings.Contains(err.Error(), text) })
}

// isEndedDeploymentFreeze tells whether Octopus refused a write because the freeze is over. It refuses any change then.
func isEndedDeploymentFreeze(err error) bool {
	return err != nil && strings.Contains(err.Error(), "The end date must be set in the future")
}

func warnAboutKeptFreezeScope(freeze *deploymentFreezeDocument) diag.Diagnostic {
	return diag.NewWarningDiagnostic("The scope stays in Octopus", fmt.Sprintf("The deployment freeze %q (%s) has ended, and Octopus refuses every change to it. "+
		"The scope no longer blocks anything. If the freeze gets new dates, remove the scope in Octopus.", freeze.Name, freeze.ID))
}

func warnAboutUnusableFreeze(id string, consequence string, err error) diag.Diagnostic {
	return diag.NewWarningDiagnostic("Octopus can no longer evaluate the deployment freeze", fmt.Sprintf("%s, because Octopus answers for %s: %s\n\n"+
		"This can block the deployments of every project. Remove the freeze, or replace it with terraform apply -replace.", consequence, id, err))
}

func warnAboutFinishedSchedule(freeze *deploymentFreezeDocument) diag.Diagnostics {
	var diags diag.Diagnostics
	if freeze.RecurringSchedule != nil && freeze.RecurringSchedule.StartDate == nil {
		diags.AddAttributeWarning(path.Root("recurring_schedule"), "The deployment freeze does not occur again",
			fmt.Sprintf("Octopus finds no current or future occurrence for the schedule of %q.", freeze.Name))
	}
	return diags
}

func (f *deploymentFreezeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !deploymentFreezeID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("%q is not the ID of a deployment freeze, such as DeploymentFreezes-1.", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan plans the UTC offset of the schedule, and warns about a schedule that does something else than it seems to say.
func (f *deploymentFreezeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var start, end timetypes.RFC3339
	var configured types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("start"), &start)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("end"), &end)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("recurring_schedule"), &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	from, startErr := time.Parse(time.RFC3339, start.ValueString())
	until, endErr := time.Parse(time.RFC3339, end.ValueString())
	if startErr == nil && endErr == nil && !until.After(from) {
		resp.Diagnostics.AddAttributeError(path.Root("end"), "Invalid deployment freeze", "end must be after start.")
		return
	}
	if configured.IsNull() || configured.IsUnknown() {
		return
	}

	var schedule recurringScheduleModel
	resp.Diagnostics.Append(configured.As(ctx, &schedule, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}
	if schedule.UtcOffsetInMinutes.IsNull() {
		schedule.UtcOffsetInMinutes = types.Int64Unknown()
		if startErr == nil {
			_, seconds := from.Zone()
			schedule.UtcOffsetInMinutes = types.Int64Value(int64(seconds / 60))
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("recurring_schedule").AtName("utc_offset_in_minutes"), schedule.UtcOffsetInMinutes)...)
	}
	if startErr != nil || endErr != nil || schedule.UtcOffsetInMinutes.IsUnknown() {
		return
	}
	zone := time.FixedZone("", int(schedule.UtcOffsetInMinutes.ValueInt64())*60)
	for _, warning := range deploymentFreezeWarnings(schedule, from.In(zone), until.In(zone)) {
		resp.Diagnostics.AddAttributeWarning(path.Root("recurring_schedule"), "Check when the deployment freeze applies", warning)
	}
}

const hoursPerWeek = 7 * 24 * time.Hour

// deploymentFreezeWarnings takes the times in the UTC offset of the schedule.
func deploymentFreezeWarnings(schedule recurringScheduleModel, start time.Time, end time.Time) []string {
	var warnings []string
	duration := end.Sub(start)
	unit := time.Duration(max(schedule.Unit.ValueInt64(), 1))
	period := map[string]time.Duration{"Daily": 24 * time.Hour, "Weekly": hoursPerWeek, "Monthly": 28 * 24 * time.Hour, "Annually": 365 * 24 * time.Hour}[schedule.Type.ValueString()]
	if period > 0 && unit <= math.MaxInt64/period && duration >= period*unit {
		warnings = append(warnings, "The next freeze starts before the last one has ended, so there is no time without a freeze. end is the end of one freeze. Use end_on_date for the end of the schedule.")
	}

	timeOfDay := time.Duration(start.Hour())*time.Hour + time.Duration(start.Minute())*time.Minute
	switch schedule.Type.ValueString() {
	case "Weekly":
		if weeklyFreezeIsCut(util.StringElements(schedule.DaysOfWeek), timeOfDay, duration, unit == 1) {
			warnings = append(warnings, "Octopus ends a Weekly freeze at midnight between Saturday and Sunday, in the UTC offset of the schedule, although this one should last longer. "+
				"Deployments are possible from then on. For a freeze that passes this midnight, use type Daily with a unit of 7 and a start on the day it begins.")
		}
	case "Monthly":
		if start.Year() == end.Year() && start.Month() == end.Month() && monthlyFreezeIsCut(schedule, start, timeOfDay+duration, int(min(unit, 12))) {
			warnings = append(warnings, "Octopus ends this Monthly freeze at the end of the month, in the UTC offset of the schedule. In some months it should last longer, "+
				"and deployments are possible from then on. Choose a start and an end that are in two months, such as January 31 and February 1, and Octopus lets every freeze pass the end of the month.")
		}
	}
	return warnings
}

// weeklyFreezeIsCut tells whether a freeze should pass the end of the week, and the days of the next week do not cover the rest.
func weeklyFreezeIsCut(days []string, timeOfDay time.Duration, duration time.Duration, everyWeek bool) bool {
	var starts []time.Duration
	for day := time.Sunday; day <= time.Saturday; day++ {
		if slices.Contains(days, day.String()) {
			starts = append(starts, time.Duration(day)*24*time.Hour+timeOfDay)
		}
	}
	if len(starts) == 0 {
		return false
	}
	rest := starts[len(starts)-1] + duration - hoursPerWeek
	covered := time.Duration(0)
	for _, start := range starts {
		if everyWeek && start <= covered {
			covered = start + duration
		}
	}
	return rest > covered
}

// monthlyFreezeIsCut looks at the freezes of the next ten years, because the months differ in length. length is the time from
// midnight of the first day until the end of the freeze.
func monthlyFreezeIsCut(schedule recurringScheduleModel, start time.Time, length time.Duration, unit int) bool {
	for month := 0; month < 120; month += unit {
		first := time.Date(start.Year(), start.Month()+time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		lastDay := first.AddDate(0, 1, -1).Day()
		if day := monthlyFreezeDay(schedule, first, lastDay); day >= 1 && day <= lastDay && time.Duration(day-1)*24*time.Hour+length > time.Duration(lastDay)*24*time.Hour {
			return true
		}
	}
	return false
}

// monthlyFreezeDay is the day on which the freeze of a month starts.
func monthlyFreezeDay(schedule recurringScheduleModel, first time.Time, lastDay int) int {
	last := first.AddDate(0, 0, lastDay-1).Weekday()
	if schedule.MonthlyScheduleType.ValueString() == "DateOfMonth" {
		switch date := schedule.DateOfMonth.ValueString(); {
		case date == "LW" && last == time.Saturday:
			return lastDay - 1
		case date == "LW" && last == time.Sunday:
			return lastDay - 2
		case date == "L" || date == "LW":
			return lastDay
		default:
			day, _ := strconv.Atoi(date)
			return day
		}
	}
	for weekday := time.Sunday; weekday <= time.Saturday; weekday++ {
		if weekday.String() != schedule.DayOfWeek.ValueString() {
			continue
		}
		if schedule.DayNumberOfMonth.ValueString() == "L" {
			return lastDay - int(last-weekday+7)%7
		}
		number, _ := strconv.Atoi(schedule.DayNumberOfMonth.ValueString())
		return 1 + int(weekday-first.Weekday()+7)%7 + 7*(number-1)
	}
	return 0
}
