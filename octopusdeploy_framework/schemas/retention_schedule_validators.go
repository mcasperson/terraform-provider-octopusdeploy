package schemas

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The retention schedule takes a cron expression Octopus parses when it
// stores it, and answers a 500 for one it cannot parse. The provider refuses
// the ones it can tell are invalid while planning, so the apply is not left
// to a server error a client cannot act on.
//
// Octopus also re-spells what it stores: white space is collapsed, month and
// day-of-week names come back in three letters with a capital first letter,
// and a numeric month or day of week comes back as a name. The spelling the
// configuration uses is kept in the state (see retentionCronNormalizeKey),
// so those differences do not plan an update forever.

var _ validator.String = retentionCronValidator{}

type retentionCronValidator struct{}

func (retentionCronValidator) Description(context.Context) string {
	return "must be a cron expression of 5, 6 or 7 fields separated by single spaces, with each field in range"
}

func (v retentionCronValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (retentionCronValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := retentionCronProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Cron Expression", problem)
	}
}

// cronField describes one position of a cron expression.
type cronField struct {
	name      string
	min       int
	max       int
	names     map[string]int // lower-cased month or day-of-week name to its number
	dayOfWeek bool
}

func cronFields(count int) ([]cronField, bool) {
	month := cronField{name: "month", min: 1, max: 12, names: map[string]int{
		"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3,
		"apr": 4, "april": 4, "may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7,
		"aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9, "oct": 10, "october": 10,
		"nov": 11, "november": 11, "dec": 12, "december": 12,
	}}
	dayOfWeek := cronField{name: "day of week", min: 0, max: 7, dayOfWeek: true, names: map[string]int{
		"sun": 0, "sunday": 0, "mon": 1, "monday": 1, "tue": 2, "tues": 2, "tuesday": 2,
		"wed": 3, "wednesday": 3, "thu": 4, "thur": 4, "thurs": 4, "thursday": 4,
		"fri": 5, "friday": 5, "sat": 6, "saturday": 6,
	}}
	switch count {
	case 5:
		return []cronField{
			{name: "minute", min: 0, max: 59}, {name: "hour", min: 0, max: 23},
			{name: "day", min: 1, max: 31}, month, dayOfWeek,
		}, true
	case 6:
		return []cronField{
			{name: "second", min: 0, max: 59}, {name: "minute", min: 0, max: 59},
			{name: "hour", min: 0, max: 23}, {name: "day", min: 1, max: 31}, month, dayOfWeek,
		}, true
	case 7:
		fields, _ := cronFields(6)
		return append(fields, cronField{name: "year", min: 1, max: 9999}), true
	}
	return nil, false
}

func retentionCronProblem(expression string) string {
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
	fields, ok := cronFields(len(parts))
	if !ok {
		return fmt.Sprintf("the cron expression has %d fields and Octopus expects 5, 6 or 7", len(parts))
	}
	for i, field := range fields {
		if problem := cronFieldProblem(parts[i], field); problem != "" {
			return problem
		}
	}
	if problem := retentionCronFebruaryProblem(parts, fields); problem != "" {
		return problem
	}
	return ""
}

func cronFieldProblem(field string, spec cronField) string {
	for _, item := range strings.Split(field, ",") {
		if item == "" {
			return fmt.Sprintf("the %s field %q has an empty item", spec.name, field)
		}
		if problem := cronItemProblem(item, spec); problem != "" {
			return problem
		}
	}
	return ""
}

func cronItemProblem(item string, spec cronField) string {
	base, step, hasStep := strings.Cut(item, "/")
	if hasStep {
		if strings.Contains(step, "/") {
			return fmt.Sprintf("the %s item %q has more than one step", spec.name, item)
		}
		n, err := strconv.Atoi(step)
		if err != nil || n <= 0 {
			return fmt.Sprintf("the %s item %q has a step that is not a positive number", spec.name, item)
		}
		if n > spec.max {
			return fmt.Sprintf("the %s item %q has a step larger than the field's maximum of %d", spec.name, item, spec.max)
		}
	}
	_, _, isRange, ok := parseCronRange(base, spec)
	if !ok {
		return fmt.Sprintf("the %s item %q is not a number, a name, `*`, or a range", spec.name, item)
	}
	// Octopus drops the step of a range in a month or day-of-week field when
	// it renders the field as names, so the step would be lost silently.
	if isRange && hasStep && spec.names != nil {
		return fmt.Sprintf("the %s item %q has a step on a range, which Octopus drops when it stores the field as names", spec.name, item)
	}
	return ""
}

// parseCronRange answers the endpoints of a `*`, a single value, or a
// `lo-hi` range. The last result is false for anything else.
func parseCronRange(base string, spec cronField) (int, int, bool, bool) {
	if base == "*" {
		return spec.min, spec.max, false, true
	}
	if strings.Count(base, "-") > 1 {
		return 0, 0, false, false
	}
	if loStr, hiStr, ok := strings.Cut(base, "-"); ok {
		lo, okLo := cronValue(loStr, spec)
		hi, okHi := cronValue(hiStr, spec)
		if !okLo || !okHi {
			return 0, 0, false, false
		}
		return lo, hi, true, true
	}
	if value, ok := cronValue(base, spec); ok {
		return value, value, false, true
	}
	return 0, 0, false, false
}

func cronValue(text string, spec cronField) (int, bool) {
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

// retentionCronFebruaryProblem refuses a day of 30 or 31 in February, which
// Octopus refuses with "Nice try, but February 30 and 31 don't exist."
func retentionCronFebruaryProblem(parts []string, fields []cronField) string {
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
	if !cronFieldResolvesToOnly(parts[monthIndex], fields[monthIndex], 2) {
		return ""
	}
	for _, item := range strings.Split(parts[dayIndex], ",") {
		base, _, _ := strings.Cut(item, "/")
		if base == "*" {
			continue
		}
		lo, hi, isRange, ok := parseCronRange(base, fields[dayIndex])
		if !ok {
			continue
		}
		if !isRange && (lo == 30 || lo == 31) {
			return "February has no day 30 or 31"
		}
		if isRange && hi >= 30 {
			return "February has no day 30 or 31"
		}
	}
	return ""
}

func cronFieldResolvesToOnly(field string, spec cronField, want int) bool {
	for _, item := range strings.Split(field, ",") {
		base, _, _ := strings.Cut(item, "/")
		lo, hi, isRange, ok := parseCronRange(base, spec)
		if !ok || lo != want || (isRange && hi != want) {
			return false
		}
	}
	return true
}

// retentionCronNormalizeKey answers a spelling-independent form of a cron
// expression, so two expressions Octopus treats alike compare equal: field
// case, full or three-letter names, numeric names, collapsed white space, a
// step dropped from a named range, and a `0/n` day-of-week step are all
// normalised. It is used to keep the configured spelling in the state.
func retentionCronNormalizeKey(expression string) string {
	parts := strings.Fields(expression)
	fields, ok := cronFields(len(parts))
	if !ok {
		return strings.ToLower(strings.Join(parts, " "))
	}
	for i, field := range fields {
		parts[i] = cronNormalizeField(parts[i], field)
	}
	return strings.Join(parts, " ")
}

func cronNormalizeField(field string, spec cronField) string {
	items := strings.Split(field, ",")
	for i, item := range items {
		items[i] = cronNormalizeItem(item, spec)
	}
	return strings.Join(items, ",")
}

func cronNormalizeItem(item string, spec cronField) string {
	base, step, hasStep := strings.Cut(item, "/")
	if base == "*" {
		if hasStep {
			return "*/" + step
		}
		return "*"
	}
	lo, hi, isRange, ok := parseCronRange(base, spec)
	if !ok {
		return strings.ToLower(item)
	}
	if !isRange {
		if spec.names != nil {
			if lo == spec.min && hasStep && spec.dayOfWeek {
				return "*/" + step
			}
			return cronNameFor(spec, lo) + cronStepSuffix(hasStep, step)
		}
		return strconv.Itoa(lo) + cronStepSuffix(hasStep, step)
	}
	if spec.names != nil {
		// Octopus drops the step of a named range.
		return cronNameFor(spec, lo) + "-" + cronNameFor(spec, hi)
	}
	if hasStep {
		return strconv.Itoa(lo) + "-" + strconv.Itoa(hi) + "/" + step
	}
	return strconv.Itoa(lo) + "-" + strconv.Itoa(hi)
}

func cronStepSuffix(hasStep bool, step string) string {
	if hasStep {
		return "/" + step
	}
	return ""
}

func cronNameFor(spec cronField, value int) string {
	// 7 is Sunday, as 0 is.
	if spec.dayOfWeek && value == 7 {
		value = 0
	}
	for name, number := range spec.names {
		if number == value && len(name) == 3 {
			return name
		}
	}
	return strconv.Itoa(value)
}
