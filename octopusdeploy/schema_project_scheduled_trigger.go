package octopusdeploy

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// setProjectScheduledTrigger writes what Octopus answered to the state. The blocks
// are sets, so a value that Octopus spells differently changes the whole block:
// the spelling of the configuration is kept wherever it means the same.
func setProjectScheduledTrigger(d *schema.ResourceData, trigger *triggers.ProjectTrigger) error {
	values := map[string]interface{}{
		"name":        trigger.Name,
		"description": trigger.Description,
		"project_id":  trigger.ProjectID,
		"space_id":    trigger.SpaceID,
		"is_disabled": trigger.IsDisabled,

		// A block that is not set below was removed or replaced by another kind.
		"deploy_latest_release_action": nil,
		"deploy_new_release_action":    nil,
		"run_runbook_action":           nil,
		"once_daily_schedule":          nil,
		"continuous_daily_schedule":    nil,
		"days_per_month_schedule":      nil,
		"cron_expression_schedule":     nil,
	}

	var tenants []string
	switch action := trigger.Action.(type) {
	case *actions.DeployLatestReleaseAction:
		current := scheduledTriggerBlock(d, "deploy_latest_release_action")
		source := ""
		if len(action.SourceEnvironments) > 0 {
			source = action.SourceEnvironments[0]
		}
		values["deploy_latest_release_action"] = []map[string]interface{}{{
			"source_environment_id":      keepCase(current["source_environment_id"], source),
			"destination_environment_id": keepCase(current["destination_environment_id"], action.DestinationEnvironment),
			"should_redeploy":            action.ShouldRedeploy,
		}}
		values["channel_id"] = action.Channel
		tenants = action.Tenants
	case *actions.DeployNewReleaseAction:
		current := scheduledTriggerBlock(d, "deploy_new_release_action")
		gitReference := ""
		if action.VersionControlReference != nil {
			gitReference = action.VersionControlReference.GitRef
		}
		values["deploy_new_release_action"] = []map[string]interface{}{{
			"destination_environment_id": keepCase(current["destination_environment_id"], action.Environment),
			"git_reference":              gitReference,
		}}
		values["channel_id"] = action.Channel
		tenants = action.Tenants
	case *actions.RunRunbookAction:
		// A runbook has no channel, so a configured channel_id is left as it is.
		current := scheduledTriggerBlock(d, "run_runbook_action")
		values["run_runbook_action"] = []map[string]interface{}{{
			"runbook_id":             keepCase(current["runbook_id"], action.Runbook),
			"target_environment_ids": keepOrderOfEqualSet(current["target_environment_ids"], action.Environments),
		}}
		tenants = action.Tenants
	default:
		return fmt.Errorf("the action of project trigger %s in space %s is not one that a scheduled trigger can have, which this resource cannot manage", trigger.GetID(), trigger.SpaceID)
	}
	values["tenant_ids"] = keepOrderOfEqualSet(d.Get("tenant_ids"), tenants)

	switch filter := trigger.Filter.(type) {
	case *filters.OnceDailyScheduledTriggerFilter:
		current := scheduledTriggerBlock(d, "once_daily_schedule")
		values["once_daily_schedule"] = []map[string]interface{}{{
			"start_time":   keepEqualTime(current["start_time"], &filter.Start),
			"days_of_week": keepOrderOfEqualSet(current["days_of_week"], flattenScheduledTriggerWeekdays(filter.Days)),
		}}
		values["timezone"] = filter.TimeZone
	case *filters.ContinuousDailyScheduledTriggerFilter:
		current := scheduledTriggerBlock(d, "continuous_daily_schedule")
		interval := ""
		if filter.Interval != nil {
			interval = filter.Interval.String()
		}
		values["continuous_daily_schedule"] = []map[string]interface{}{{
			"interval":        keepCase(current["interval"], interval),
			"hour_interval":   keepUnusedInterval(current["hour_interval"], filter.HourInterval),
			"minute_interval": keepUnusedInterval(current["minute_interval"], filter.MinuteInterval),
			"run_after":       keepEqualTime(current["run_after"], filter.RunAfter),
			"run_until":       keepEqualTime(current["run_until"], filter.RunUntil),
			"days_of_week":    keepOrderOfEqualSet(current["days_of_week"], flattenScheduledTriggerWeekdays(filter.Days)),
		}}
		values["timezone"] = filter.TimeZone
	case *filters.DaysPerMonthScheduledTriggerFilter:
		current := scheduledTriggerBlock(d, "days_per_month_schedule")
		day := ""
		if filter.Day != nil {
			day = filter.Day.String()
		}
		values["days_per_month_schedule"] = []map[string]interface{}{{
			"start_time":            keepEqualTime(current["start_time"], &filter.Start),
			"monthly_schedule_type": keepCase(current["monthly_schedule_type"], filter.MonthlySchedule.String()),
			"date_of_month":         filter.DateOfMonth,
			"day_number_of_month":   filter.DayNumberOfMonth,
			"day_of_week":           keepCase(current["day_of_week"], day),
		}}
		values["timezone"] = filter.TimeZone
	case *filters.CronScheduledTriggerFilter:
		values["cron_expression_schedule"] = []map[string]interface{}{{
			"cron_expression": filter.CronExpression,
		}}
		values["timezone"] = filter.TimeZone
	default:
		return fmt.Errorf("project trigger %s in space %s is not a scheduled trigger that this resource can manage", trigger.GetID(), trigger.SpaceID)
	}

	// An import can name the trigger in another case.
	d.SetId(trigger.GetID())
	for key, value := range values {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("error setting %s: %w", key, err)
		}
	}
	return nil
}

// scheduledTriggerBlock returns the values of a block that can be written once, or
// nil when it is not there.
func scheduledTriggerBlock(d *schema.ResourceData, key string) map[string]interface{} {
	set, ok := d.Get(key).(*schema.Set)
	if !ok || set.Len() == 0 {
		return nil
	}
	block, _ := set.List()[0].(map[string]interface{})
	return block
}

// keepCase returns the current value when it differs from the answer only in case.
func keepCase(current interface{}, answered string) string {
	if configured, ok := current.(string); ok && strings.EqualFold(configured, answered) {
		return configured
	}
	return answered
}

// keepUnusedInterval returns the current value when Octopus has none. It keeps
// only the interval that the schedule uses.
func keepUnusedInterval(current interface{}, answered *int16) int {
	if answered != nil {
		return int(*answered)
	}
	configured, _ := current.(int)
	return configured
}

// keepEqualTime returns the current value when it names the same time. Octopus
// answers times to the millisecond.
func keepEqualTime(current interface{}, answered *time.Time) string {
	if answered == nil {
		return ""
	}
	if configured, ok := current.(string); ok {
		if parsed, err := time.Parse(filters.RFC3339NanoNoZone, configured); err == nil && parsed.Truncate(time.Millisecond).Equal(answered.Truncate(time.Millisecond)) {
			return configured
		}
	}
	return answered.Format(filters.RFC3339NanoNoZone)
}

func flattenScheduledTriggerWeekdays(days []filters.Weekday) []string {
	names := make([]string, 0, len(days))
	for _, day := range days {
		names = append(names, day.String())
	}

	return names
}

// expandEnum finds the value with the given name, ignoring case. The parsers of
// the client library don't ignore it, and answer the first value with their error.
func expandEnum[T fmt.Stringer](name string, values []T) (T, error) {
	for _, value := range values {
		if strings.EqualFold(value.String(), name) {
			return value, nil
		}
	}
	var none T
	return none, fmt.Errorf("%q is not one of %v", name, values)
}

// expandScheduledTriggerWeekdays leaves out repeated days. Octopus adds the days up
// as flags, so Monday twice would be stored as Tuesday.
func expandScheduledTriggerWeekdays(names interface{}) ([]filters.Weekday, error) {
	days := []filters.Weekday{}
	seen := map[filters.Weekday]bool{}
	for _, name := range getSliceFromTerraformTypeList(names) {
		day, err := expandEnum(name, filters.WeekdayValues())
		if err != nil {
			return nil, fmt.Errorf("days_of_week: %w", err)
		}
		if !seen[day] {
			seen[day] = true
			days = append(days, day)
		}
	}
	return days, nil
}

func expandScheduledTriggerAction(d *schema.ResourceData) (actions.ITriggerAction, error) {
	channel := d.Get("channel_id").(string)
	tenants := dedupeTriggerIDs(getSliceFromTerraformTypeList(d.Get("tenant_ids")))
	if tenants == nil {
		tenants = []string{}
	}

	if block := scheduledTriggerBlock(d, "deploy_latest_release_action"); block != nil {
		action := actions.NewDeployLatestReleaseAction(
			block["destination_environment_id"].(string),
			block["should_redeploy"].(bool),
			[]string{block["source_environment_id"].(string)},
			"",
		)
		action.Channel = channel
		action.Tenants = tenants
		return action, nil
	}

	if block := scheduledTriggerBlock(d, "deploy_new_release_action"); block != nil {
		action := actions.NewDeployNewReleaseAction(
			block["destination_environment_id"].(string),
			"",
			&actions.VersionControlReference{GitRef: block["git_reference"].(string)},
		)
		action.Channel = channel
		action.Tenants = tenants
		return action, nil
	}

	if block := scheduledTriggerBlock(d, "run_runbook_action"); block != nil {
		action := actions.NewRunRunbookAction()
		action.Runbook = block["runbook_id"].(string)
		action.Environments = dedupeTriggerIDs(getSliceFromTerraformTypeList(block["target_environment_ids"]))
		action.Tenants = tenants
		return action, nil
	}

	return nil, fmt.Errorf("one of %s is required", strings.Join(scheduledTriggerActions, ", "))
}

func expandScheduledTriggerFilter(d *schema.ResourceData) (filters.ITriggerFilter, error) {
	timezone := d.Get("timezone").(string)

	if block := scheduledTriggerBlock(d, "once_daily_schedule"); block != nil {
		start, err := time.Parse(filters.RFC3339NanoNoZone, block["start_time"].(string))
		if err != nil {
			return nil, err
		}
		days, err := expandScheduledTriggerWeekdays(block["days_of_week"])
		if err != nil {
			return nil, err
		}

		filter := filters.NewOnceDailyScheduledTriggerFilter(days, start)
		filter.TimeZone = timezone
		return filter, nil
	}

	if block := scheduledTriggerBlock(d, "continuous_daily_schedule"); block != nil {
		interval, err := expandEnum(block["interval"].(string), filters.DailyScheduledIntervalValues())
		if err != nil {
			return nil, err
		}
		runAfter, err := time.Parse(filters.RFC3339NanoNoZone, block["run_after"].(string))
		if err != nil {
			return nil, err
		}
		runUntil, err := time.Parse(filters.RFC3339NanoNoZone, block["run_until"].(string))
		if err != nil {
			return nil, err
		}
		days, err := expandScheduledTriggerWeekdays(block["days_of_week"])
		if err != nil {
			return nil, err
		}

		filter := filters.NewContinuousDailyScheduledTriggerFilter(days, timezone)
		filter.Interval = &interval
		filter.RunAfter = &runAfter
		filter.RunUntil = &runUntil

		switch interval {
		case filters.OnceHourly:
			hours := int16(block["hour_interval"].(int))
			filter.HourInterval = &hours
		case filters.OnceEveryMinute:
			minutes := int16(block["minute_interval"].(int))
			filter.MinuteInterval = &minutes
		}
		return filter, nil
	}

	if block := scheduledTriggerBlock(d, "days_per_month_schedule"); block != nil {
		start, err := time.Parse(filters.RFC3339NanoNoZone, block["start_time"].(string))
		if err != nil {
			return nil, err
		}
		scheduleType, err := expandEnum(block["monthly_schedule_type"].(string), filters.MonthlyScheduleValues())
		if err != nil {
			return nil, err
		}
		day, err := expandEnum(block["day_of_week"].(string), filters.WeekdayValues())
		if err != nil {
			return nil, err
		}

		filter := filters.NewDaysPerMonthScheduledTriggerFilter(scheduleType, start)
		filter.DateOfMonth = block["date_of_month"].(string)
		filter.DayNumberOfMonth = block["day_number_of_month"].(string)
		filter.Day = &day
		filter.TimeZone = timezone
		return filter, nil
	}

	if block := scheduledTriggerBlock(d, "cron_expression_schedule"); block != nil {
		return filters.NewCronScheduledTriggerFilter(block["cron_expression"].(string), timezone), nil
	}

	return nil, fmt.Errorf("one of %s is required", strings.Join(scheduledTriggerSchedules, ", "))
}

func expandProjectScheduledTrigger(d *schema.ResourceData, project *projects.Project) (*triggers.ProjectTrigger, error) {
	action, err := expandScheduledTriggerAction(d)
	if err != nil {
		return nil, err
	}
	filter, err := expandScheduledTriggerFilter(d)
	if err != nil {
		return nil, err
	}

	return triggers.NewProjectTrigger(d.Get("name").(string), d.Get("description").(string), d.Get("is_disabled").(bool), project, action, filter), nil
}

// Octopus requires one of each.
var (
	scheduledTriggerActions   = []string{"deploy_latest_release_action", "deploy_new_release_action", "run_runbook_action"}
	scheduledTriggerSchedules = []string{"once_daily_schedule", "continuous_daily_schedule", "days_per_month_schedule", "cron_expression_schedule"}
)

// validateScheduledTriggerTime refuses a time that has a time zone or can't be
// read.
func validateScheduledTriggerTime(value interface{}, key string) ([]string, []error) {
	if _, err := time.Parse(filters.RFC3339NanoNoZone, value.(string)); err != nil {
		return nil, []error{fmt.Errorf("expected %q to be a date and time without a time zone, such as 2026-01-01T09:00:00, got %q", key, value)}
	}
	return nil, nil
}

func getScheduledTriggerTimeSchema(description string) *schema.Schema {
	return &schema.Schema{
		Required:         true,
		Description:      description + " Write it as a date and time without a time zone, such as `2026-01-01T09:00:00`; `timezone` gives the zone.",
		Type:             schema.TypeString,
		ValidateDiagFunc: validation.ToDiagFunc(validateScheduledTriggerTime),
	}
}

func getScheduledTriggerDaysOfWeekSchema() *schema.Schema {
	return &schema.Schema{
		Required:    true,
		MinItems:    1,
		Description: "The days of the week to run the trigger, such as `Monday`. The order is not significant.",
		Type:        schema.TypeList,
		Elem: &schema.Schema{
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsDayOfTheWeek(true)),
		},
	}
}

// getTriggerIDElementSchema refuses an empty ID, which Octopus drops from the list.
func getTriggerIDElementSchema() *schema.Schema {
	return &schema.Schema{
		Type:             schema.TypeString,
		ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
	}
}

func getProjectScheduledTriggerSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Description:      "The name of the trigger. Octopus removes white space around it.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"description": {
			Description:      "A description of the trigger. Octopus removes white space around it.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
		},
		"project_id": {
			Description:      "The ID of the project to attach the trigger. Changing it replaces the trigger, because Octopus can't move a trigger to another project.",
			DiffSuppressFunc: suppressCaseDifference,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			ForceNew:         true,
		},
		"space_id": {
			Computed:         true,
			DiffSuppressFunc: suppressCaseDifference,
			Optional:         true,
			Description:      "The ID of the space that holds the project. Defaults to the space the provider is configured for. Changing it replaces the trigger.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			ForceNew:         true,
		},
		"deploy_latest_release_action": {
			Description:  "Configuration for deploying the latest release. Can not be used with 'deploy_new_release_action' or 'run_runbook_action'.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getDeployLatestReleaseActionSchema()},
			ExactlyOneOf: scheduledTriggerActions,
			MaxItems:     1,
		},
		"deploy_new_release_action": {
			Description:  "Configuration for deploying a new release. Can not be used with 'deploy_latest_release_action' or 'run_runbook_action'.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getDeployNewReleaseActionSchema()},
			ExactlyOneOf: scheduledTriggerActions,
			MaxItems:     1,
		},
		"run_runbook_action": {
			Description:  "Configuration for running a runbook. Can not be used with 'deploy_latest_release_action' or 'deploy_new_release_action'.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getRunRunbookActionSchema()},
			ExactlyOneOf: scheduledTriggerActions,
			MaxItems:     1,
		},
		"channel_id": {
			Description:      "The ID of the channel to use when creating the release. Octopus uses the default channel when this is left out. A trigger that runs a runbook does not use it.",
			DiffSuppressFunc: suppressCaseDifference,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"tenant_ids": {
			Description: "The IDs of the tenants to deploy to. The order is not significant.",
			Elem:        getTriggerIDElementSchema(),
			Optional:    true,
			Type:        schema.TypeList,
		},
		"is_disabled": {
			Description: "Indicates whether the trigger is disabled.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"timezone": {
			Description:      "The timezone for the trigger.",
			Optional:         true,
			Default:          "UTC",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validateScheduledTriggerTimezone),
		},
		"once_daily_schedule": {
			Description:  "Runs the trigger once a day, on the given days of the week. Exactly one schedule is required.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getOnceDailyScheduleSchema()},
			ExactlyOneOf: scheduledTriggerSchedules,
			MaxItems:     1,
		},
		"continuous_daily_schedule": {
			Description:  "Runs the trigger repeatedly between two times of the day, on the given days of the week. Exactly one schedule is required.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getContinuousDailyScheduleSchema()},
			ExactlyOneOf: scheduledTriggerSchedules,
			MaxItems:     1,
		},
		"days_per_month_schedule": {
			Description:  "Runs the trigger once a month. Exactly one schedule is required.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getDaysPerMonthScheduleSchema()},
			ExactlyOneOf: scheduledTriggerSchedules,
			MaxItems:     1,
		},
		"cron_expression_schedule": {
			Description:  "Runs the trigger on the schedule of a cron expression. Exactly one schedule is required.",
			Optional:     true,
			Type:         schema.TypeSet,
			Elem:         &schema.Resource{Schema: getCronExpressionScheduleSchema()},
			ExactlyOneOf: scheduledTriggerSchedules,
			MaxItems:     1,
		},
	}
}

// DeployLatestRelease
func getDeployLatestReleaseActionSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"source_environment_id": {
			Required:         true,
			Description:      "The environment ID to use when selecting the release to deploy from.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"destination_environment_id": {
			Required:         true,
			Description:      "The environment ID to deploy the selected release to.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"should_redeploy": {
			Description: "Enable to re-deploy to the deployment targets even if they are already up-to-date with the current deployment.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
	}
}

// DeployNewRelease
func getDeployNewReleaseActionSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"destination_environment_id": {
			Required:         true,
			Description:      "The environment ID to deploy the selected release to.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"git_reference": {
			Optional:    true,
			Description: "The git reference to use when creating the release. Can be a branch, tag, or commit hash.",
			Type:        schema.TypeString,
		},
	}
}

func getRunRunbookActionSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"target_environment_ids": {
			Required:    true,
			Description: "The IDs of the environments to run the runbook in. The order is not significant.",
			MinItems:    1,
			Type:        schema.TypeList,
			Elem:        getTriggerIDElementSchema(),
		},
		"runbook_id": {
			Required:         true,
			Description:      "The ID of the runbook to run.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
	}
}

// OnceDailySchedule
func getOnceDailyScheduleSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"start_time":   getScheduledTriggerTimeSchema("The time of day to start the trigger."),
		"days_of_week": getScheduledTriggerDaysOfWeekSchema(),
	}
}

// ContinuousDailySchedule
func getContinuousDailyScheduleSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"interval": {
			Required:    true,
			Description: "How often to run the trigger: `OnceHourly` with `hour_interval`, or `OnceEveryMinute` with `minute_interval`. Octopus refuses `OnceDaily` here; use `once_daily_schedule` instead.",
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"OnceHourly",
				"OnceEveryMinute",
			}, true)),
		},
		"hour_interval": {
			Optional:         true,
			Default:          0,
			Description:      "How often to run the trigger in hours. Only used when the interval is set to 'OnceHourly'.",
			Type:             schema.TypeInt,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, math.MaxInt16)),
		},
		"minute_interval": {
			Optional:         true,
			Default:          0,
			Description:      "How often to run the trigger in minutes. Only used when the interval is set to 'OnceEveryMinute'.",
			Type:             schema.TypeInt,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, math.MaxInt16)),
		},
		"run_after":    getScheduledTriggerTimeSchema("The time of day to start the trigger."),
		"run_until":    getScheduledTriggerTimeSchema("The time of day to end the trigger."),
		"days_of_week": getScheduledTriggerDaysOfWeekSchema(),
	}
}

// DaysPerMonthSchedule
func getDaysPerMonthScheduleSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"start_time": getScheduledTriggerTimeSchema("The time of day to start the trigger."),
		"monthly_schedule_type": {
			Required:    true,
			Description: "The type of monthly schedule to run the trigger",
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"DateOfMonth",
				"DayOfMonth",
			}, true)),
		},
		"date_of_month": {
			Optional:         true,
			Description:      "Which date of the month to run the trigger. String number between 1 - 31 Incl. or L for the last day of the month. Required when monthly_schedule_type is 'DateOfMonth'.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validateScheduledTriggerOrdinal(31)),
		},
		"day_number_of_month": {
			Optional:         true,
			Description:      "Which ordinal day of the week to run the trigger on. String number between 1 - 4 Incl. or L for the last occurrence of day_of_week for the month. Required when monthly_schedule_type is 'DayOfMonth'.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validateScheduledTriggerOrdinal(4)),
		},
		"day_of_week": {
			// API defaults to Sunday which will cause this resource to have a diff if it is not set in state
			Default:          "Sunday",
			Optional:         true,
			Description:      "Which day of the week to run the trigger on. Required when monthly_schedule_type is set to 'DayOfMonth'.",
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsDayOfTheWeek(true)),
		},
	}
}

// CronExpressionSchedule
func getCronExpressionScheduleSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"cron_expression": {
			Description:      "The cron expression for the schedule, with 5, 6 or 7 fields separated by single spaces.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validateScheduledTriggerCron),
		},
	}
}
