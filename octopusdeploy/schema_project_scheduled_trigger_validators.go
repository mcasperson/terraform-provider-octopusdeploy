package octopusdeploy

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Plan-time refusals for values Octopus only refuses at apply, measured
// against 2027.0.13669 with a project row seeded in the database.

// validateScheduledTriggerTimezone refuses a zone Octopus cannot find.
func validateScheduledTriggerTimezone(value interface{}, key string) ([]string, []error) {
	text := value.(string)
	if text == "" {
		return nil, []error{fmt.Errorf("expected %q to be a known timezone such as UTC or America/New_York, got %q", key, value)}
	}
	if text != strings.TrimSpace(text) {
		return nil, []error{fmt.Errorf("expected %q to be a timezone without surrounding white space, got %q", key, value)}
	}
	// Go reads "Local" as the zone of this machine; Octopus has no such zone.
	if _, err := time.LoadLocation(text); err != nil || text == "Local" {
		return nil, []error{fmt.Errorf("expected %q to be a known timezone such as UTC or America/New_York, got %q", key, value)}
	}
	return nil, nil
}

// validateScheduledTriggerCron refuses a cron expression Octopus cannot parse.
func validateScheduledTriggerCron(value interface{}, key string) ([]string, []error) {
	if problem := scheduledCronProblem(value.(string)); problem != "" {
		return nil, []error{fmt.Errorf("%s: %s", key, problem)}
	}
	return nil, nil
}

func scheduledCronProblem(expression string) string {
	if strings.TrimSpace(expression) == "" {
		return "the cron expression is empty or nothing but white space; Octopus refuses it"
	}
	if expression != strings.TrimSpace(expression) {
		return "the cron expression starts or ends with white space, which Octopus trims as it stores it"
	}
	if strings.ContainsAny(expression, "\t\n\r") {
		return "the cron expression contains a tab or a line break; Octopus splits fields on single spaces only"
	}
	parts := strings.Split(expression, " ")
	for _, part := range parts {
		if part == "" {
			return "the cron expression has fields separated by more than one space; Octopus expects single spaces"
		}
	}
	fields, ok := scheduledCronFields(len(parts))
	if !ok {
		return fmt.Sprintf("the cron expression has %d fields and Octopus expects 5, 6 or 7", len(parts))
	}
	for i, field := range fields {
		if problem := scheduledCronFieldProblem(parts[i], field); problem != "" {
			return problem
		}
	}
	return scheduledCronFebruaryProblem(parts, fields)
}

type scheduledCronField struct {
	name  string
	min   int
	max   int
	names map[string]int
}

func scheduledCronFields(count int) ([]scheduledCronField, bool) {
	month := scheduledCronField{name: "month", min: 1, max: 12, names: map[string]int{
		"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3,
		"apr": 4, "april": 4, "may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7,
		"aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9, "oct": 10, "october": 10,
		"nov": 11, "november": 11, "dec": 12, "december": 12,
	}}
	dayOfWeek := scheduledCronField{name: "day of week", min: 0, max: 7, names: map[string]int{
		"sun": 0, "sunday": 0, "mon": 1, "monday": 1, "tue": 2, "tues": 2, "tuesday": 2,
		"wed": 3, "wednesday": 3, "thu": 4, "thur": 4, "thurs": 4, "thursday": 4,
		"fri": 5, "friday": 5, "sat": 6, "saturday": 6,
	}}
	switch count {
	case 5:
		return []scheduledCronField{
			{name: "minute", min: 0, max: 59}, {name: "hour", min: 0, max: 23},
			{name: "day", min: 1, max: 31}, month, dayOfWeek,
		}, true
	case 6:
		return []scheduledCronField{
			{name: "second", min: 0, max: 59}, {name: "minute", min: 0, max: 59},
			{name: "hour", min: 0, max: 23}, {name: "day", min: 1, max: 31}, month, dayOfWeek,
		}, true
	case 7:
		fields, _ := scheduledCronFields(6)
		return append(fields, scheduledCronField{name: "year", min: 1, max: 9999}), true
	}
	return nil, false
}

func scheduledCronFieldProblem(field string, spec scheduledCronField) string {
	for _, item := range strings.Split(field, ",") {
		if item == "" {
			return fmt.Sprintf("the %s field %q has an empty item", spec.name, field)
		}
		base, step, hasStep := strings.Cut(item, "/")
		if hasStep {
			if strings.Contains(step, "/") {
				return fmt.Sprintf("the %s item %q has more than one step", spec.name, item)
			}
			n, err := strconv.Atoi(step)
			if err != nil || n <= 0 || n > spec.max {
				return fmt.Sprintf("the %s item %q has a step that is not a positive number no larger than %d", spec.name, item, spec.max)
			}
		}
		_, _, isRange, ok := scheduledCronRange(base, spec)
		if !ok {
			return fmt.Sprintf("the %s item %q is not a number, a name, `*`, or a range", spec.name, item)
		}
		if isRange && hasStep && spec.names != nil {
			return fmt.Sprintf("the %s item %q has a step on a range, which Octopus drops when it stores the field as names", spec.name, item)
		}
	}
	return ""
}

func scheduledCronRange(base string, spec scheduledCronField) (int, int, bool, bool) {
	if base == "*" {
		return spec.min, spec.max, false, true
	}
	if strings.Count(base, "-") > 1 {
		return 0, 0, false, false
	}
	if loStr, hiStr, ok := strings.Cut(base, "-"); ok {
		lo, okLo := scheduledCronValue(loStr, spec)
		hi, okHi := scheduledCronValue(hiStr, spec)
		if !okLo || !okHi || hi < lo {
			return 0, 0, false, false
		}
		return lo, hi, true, true
	}
	if value, ok := scheduledCronValue(base, spec); ok {
		return value, value, false, true
	}
	return 0, 0, false, false
}

func scheduledCronValue(text string, spec scheduledCronField) (int, bool) {
	if spec.names != nil {
		if value, ok := spec.names[strings.ToLower(text)]; ok {
			return value, true
		}
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < spec.min || n > spec.max {
		return 0, false
	}
	return n, true
}

func scheduledCronFebruaryProblem(parts []string, fields []scheduledCronField) string {
	dayIndex, monthIndex := -1, -1
	for i, field := range fields {
		switch field.name {
		case "day":
			dayIndex = i
		case "month":
			monthIndex = i
		}
	}
	if dayIndex < 0 || monthIndex < 0 {
		return ""
	}
	if !scheduledCronResolvesToOnly(parts[monthIndex], fields[monthIndex], 2) {
		return ""
	}
	for _, item := range strings.Split(parts[dayIndex], ",") {
		base, _, _ := strings.Cut(item, "/")
		if base == "*" {
			continue
		}
		lo, hi, isRange, ok := scheduledCronRange(base, fields[dayIndex])
		if !ok {
			continue
		}
		if !isRange && (lo == 30 || lo == 31) || isRange && hi >= 30 {
			return "February has no day 30 or 31"
		}
	}
	return ""
}

func scheduledCronResolvesToOnly(field string, spec scheduledCronField, want int) bool {
	for _, item := range strings.Split(field, ",") {
		base, _, _ := strings.Cut(item, "/")
		lo, hi, isRange, ok := scheduledCronRange(base, spec)
		if !ok || lo != want || (isRange && hi != want) {
			return false
		}
	}
	return true
}

// validateScheduledTriggerOrdinal refuses a day of the month or a day-of-week
// ordinal outside the range Octopus accepts (1..max, or L for last).
func validateScheduledTriggerOrdinal(max int) func(interface{}, string) ([]string, []error) {
	return func(value interface{}, key string) ([]string, []error) {
		text := value.(string)
		if text == "" {
			return nil, nil
		}
		if strings.EqualFold(text, "L") {
			return nil, nil
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > max {
			return nil, []error{fmt.Errorf("expected %q to be a number from 1 to %d or `L` for the last one, got %q", key, max, value)}
		}
		return nil, nil
	}
}

// planProjectScheduledTrigger refuses combinations Octopus only refuses at
// apply: an unsupported continuous interval, a zero interval, a window that
// never opens, and a monthly schedule missing its defining field.
func planProjectScheduledTrigger(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	if block := scheduledTriggerBlockFromDiff(d, "continuous_daily_schedule"); block != nil {
		interval := block["interval"].(string)
		if strings.EqualFold(interval, "OnceDaily") {
			return fmt.Errorf("continuous_daily_schedule.interval %q is not supported by Octopus; use once_daily_schedule instead", interval)
		}
		if strings.EqualFold(interval, "OnceHourly") && block["hour_interval"].(int) < 1 {
			return fmt.Errorf("continuous_daily_schedule.hour_interval must be at least 1 when interval is OnceHourly; Octopus refuses 0")
		}
		if strings.EqualFold(interval, "OnceEveryMinute") && block["minute_interval"].(int) < 1 {
			return fmt.Errorf("continuous_daily_schedule.minute_interval must be at least 1 when interval is OnceEveryMinute; Octopus refuses 0")
		}
		after, errAfter := time.Parse(filters.RFC3339NanoNoZone, block["run_after"].(string))
		until, errUntil := time.Parse(filters.RFC3339NanoNoZone, block["run_until"].(string))
		if errAfter == nil && errUntil == nil && !after.Before(until) {
			return fmt.Errorf("continuous_daily_schedule.run_after %q must be before run_until %q", block["run_after"], block["run_until"])
		}
	}
	if block := scheduledTriggerBlockFromDiff(d, "days_per_month_schedule"); block != nil {
		switch strings.ToLower(block["monthly_schedule_type"].(string)) {
		case "dateofmonth":
			if block["date_of_month"].(string) == "" {
				return fmt.Errorf("days_per_month_schedule.date_of_month is required when monthly_schedule_type is DateOfMonth")
			}
		case "dayofmonth":
			if block["day_number_of_month"].(string) == "" {
				return fmt.Errorf("days_per_month_schedule.day_number_of_month is required when monthly_schedule_type is DayOfMonth")
			}
		}
	}
	return nil
}

func scheduledTriggerBlockFromDiff(d *schema.ResourceDiff, key string) map[string]interface{} {
	set, ok := d.Get(key).(*schema.Set)
	if !ok || set.Len() == 0 {
		return nil
	}
	block, _ := set.List()[0].(map[string]interface{})
	return block
}

// dedupeTriggerIDs keeps the first spelling of each ID, ignoring case. Octopus
// drops repeats, so a repeated ID would otherwise plan a change forever.
func dedupeTriggerIDs(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[strings.ToLower(value)] {
			seen[strings.ToLower(value)] = true
			out = append(out, value)
		}
	}
	return out
}
