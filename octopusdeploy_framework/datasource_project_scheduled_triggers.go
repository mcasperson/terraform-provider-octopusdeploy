package octopusdeploy_framework

import (
	"context"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type projectScheduledTriggersDataSource struct {
	*Config
}

var _ datasource.DataSource = &projectScheduledTriggersDataSource{}
var _ datasource.DataSourceWithConfigure = &projectScheduledTriggersDataSource{}

func NewProjectScheduledTriggersDataSource() datasource.DataSource {
	return &projectScheduledTriggersDataSource{}
}

func (d *projectScheduledTriggersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ProjectScheduledTriggersDataSourceName)
}

func (d *projectScheduledTriggersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ProjectScheduledTriggerSchema{}.GetDatasourceSchema()
}

func (d *projectScheduledTriggersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *projectScheduledTriggersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.ProjectScheduledTriggersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.ProjectScheduledTriggersDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveTriggerSpaceID(d.Client, data.SpaceID)

	found, err := listProjectTriggers(d.Client, spaceID, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load scheduled triggers", err.Error())
		return
	}

	matched := selectProjectTriggers(found, projectTriggerKindScheduled)
	matched = filterProjectTriggers(matched, ids, name, partialName)
	matched = pageProjectTriggers(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.ProjectScheduledTriggersDataSourceName, len(matched))

	elements := make([]attr.Value, 0, len(matched))
	for _, trigger := range matched {
		elements = append(elements, flattenProjectScheduledTriggerForDataSource(trigger))
	}

	data.ID = triggerDataSourceID("Scheduled Triggers")
	data.Scheduled = types.ListValueMust(types.ObjectType{AttrTypes: schemas.ProjectScheduledTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// flattenProjectScheduledTriggerForDataSource reports what Octopus holds for one
// scheduled trigger. A scheduled trigger carries one action and one schedule, so
// exactly one action object and one schedule object are reported and the others
// are null; the resource accepts the same alternatives, so what is read here can
// be written back unchanged.
func flattenProjectScheduledTriggerForDataSource(trigger *triggers.ProjectTrigger) types.Object {
	channelID := types.StringNull()
	timezone := types.StringNull()
	tenantIDs := []string{}

	deployLatestRelease := types.ObjectNull(schemas.DeployLatestReleaseActionObjectType())
	deployNewRelease := types.ObjectNull(schemas.DeployNewReleaseActionObjectType())
	runRunbook := types.ObjectNull(schemas.RunRunbookActionObjectType())

	switch action := trigger.Action.(type) {
	case *actions.DeployLatestReleaseAction:
		tenantIDs = action.Tenants
		if action.Channel != "" {
			channelID = types.StringValue(action.Channel)
		}

		sourceEnvironment := types.StringNull()
		if len(action.SourceEnvironments) > 0 {
			sourceEnvironment = types.StringValue(action.SourceEnvironments[0])
		}

		deployLatestRelease = types.ObjectValueMust(schemas.DeployLatestReleaseActionObjectType(), map[string]attr.Value{
			"source_environment_id":      sourceEnvironment,
			"destination_environment_id": types.StringValue(action.DestinationEnvironment),
			"should_redeploy":            types.BoolValue(action.ShouldRedeploy),
		})
	case *actions.DeployNewReleaseAction:
		tenantIDs = action.Tenants
		if action.Channel != "" {
			channelID = types.StringValue(action.Channel)
		}

		gitReference := types.StringNull()
		if action.VersionControlReference != nil {
			gitReference = types.StringValue(action.VersionControlReference.GitRef)
		}

		deployNewRelease = types.ObjectValueMust(schemas.DeployNewReleaseActionObjectType(), map[string]attr.Value{
			"destination_environment_id": types.StringValue(action.Environment),
			"git_reference":              gitReference,
		})
	case *actions.RunRunbookAction:
		tenantIDs = action.Tenants
		runRunbook = types.ObjectValueMust(schemas.RunRunbookActionObjectType(), map[string]attr.Value{
			"runbook_id":             types.StringValue(action.Runbook),
			"target_environment_ids": flattenTriggerStringList(action.Environments),
		})
	}

	onceDaily := types.ObjectNull(schemas.OnceDailyScheduleObjectType())
	continuousDaily := types.ObjectNull(schemas.ContinuousDailyScheduleObjectType())
	daysPerMonth := types.ObjectNull(schemas.DaysPerMonthScheduleObjectType())
	cronExpression := types.ObjectNull(schemas.CronExpressionScheduleObjectType())

	switch filter := trigger.Filter.(type) {
	case *filters.OnceDailyScheduledTriggerFilter:
		timezone = types.StringValue(filter.TimeZone)
		onceDaily = types.ObjectValueMust(schemas.OnceDailyScheduleObjectType(), map[string]attr.Value{
			"start_time":   types.StringValue(filter.Start.Format(filters.RFC3339NanoNoZone)),
			"days_of_week": flattenTriggerWeekdays(filter.Days),
		})
	case *filters.ContinuousDailyScheduledTriggerFilter:
		timezone = types.StringValue(filter.TimeZone)
		continuousDaily = types.ObjectValueMust(schemas.ContinuousDailyScheduleObjectType(), map[string]attr.Value{
			"interval":        types.StringValue(triggerScheduleInterval(filter.Interval)),
			"hour_interval":   flattenTriggerIntervalCount(filter.HourInterval),
			"minute_interval": flattenTriggerIntervalCount(filter.MinuteInterval),
			"run_after":       flattenTriggerScheduleTime(filter.RunAfter),
			"run_until":       flattenTriggerScheduleTime(filter.RunUntil),
			"days_of_week":    flattenTriggerWeekdays(filter.Days),
		})
	case *filters.DaysPerMonthScheduledTriggerFilter:
		timezone = types.StringValue(filter.TimeZone)
		dayOfWeek := types.StringNull()
		if filter.Day != nil {
			dayOfWeek = types.StringValue(filter.Day.String())
		}

		daysPerMonth = types.ObjectValueMust(schemas.DaysPerMonthScheduleObjectType(), map[string]attr.Value{
			"start_time":            types.StringValue(filter.Start.Format(filters.RFC3339NanoNoZone)),
			"monthly_schedule_type": types.StringValue(filter.MonthlySchedule.String()),
			"date_of_month":         types.StringValue(filter.DateOfMonth),
			"day_number_of_month":   types.StringValue(filter.DayNumberOfMonth),
			"day_of_week":           dayOfWeek,
		})
	case *filters.CronScheduledTriggerFilter:
		timezone = types.StringValue(filter.TimeZone)
		cronExpression = types.ObjectValueMust(schemas.CronExpressionScheduleObjectType(), map[string]attr.Value{
			"cron_expression": types.StringValue(filter.CronExpression),
		})
	}

	return types.ObjectValueMust(schemas.ProjectScheduledTriggerObjectType(), map[string]attr.Value{
		"id":                           types.StringValue(trigger.GetID()),
		"name":                         types.StringValue(trigger.Name),
		"description":                  types.StringValue(trigger.Description),
		"space_id":                     types.StringValue(trigger.SpaceID),
		"project_id":                   types.StringValue(trigger.ProjectID),
		"is_disabled":                  types.BoolValue(trigger.IsDisabled),
		"channel_id":                   channelID,
		"tenant_ids":                   flattenTriggerStringList(tenantIDs),
		"timezone":                     timezone,
		"deploy_latest_release_action": deployLatestRelease,
		"deploy_new_release_action":    deployNewRelease,
		"run_runbook_action":           runRunbook,
		"once_daily_schedule":          onceDaily,
		"continuous_daily_schedule":    continuousDaily,
		"days_per_month_schedule":      daysPerMonth,
		"cron_expression_schedule":     cronExpression,
	})
}

// flattenTriggerWeekdays names the days of the week a schedule runs on, using
// the same names the resource accepts.
func flattenTriggerWeekdays(days []filters.Weekday) types.List {
	elements := make([]attr.Value, 0, len(days))
	for _, day := range days {
		elements = append(elements, types.StringValue(day.String()))
	}

	return types.ListValueMust(types.StringType, elements)
}

// flattenTriggerIntervalCount reports the hours or minutes between runs of a
// continuous schedule. Octopus answers only the count that belongs to the
// interval in use, so the other is null rather than zero.
func flattenTriggerIntervalCount(interval *int16) types.Int64 {
	if interval == nil {
		return types.Int64Null()
	}

	return types.Int64Value(int64(*interval))
}

// flattenTriggerScheduleTime reports one of the two times of a continuous
// schedule, formatted the way the resource reads and writes it: Octopus gives no
// timezone, the schedule carries one separately.
func flattenTriggerScheduleTime(value *time.Time) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(value.Format(filters.RFC3339NanoNoZone))
}

// triggerScheduleInterval names the interval of a continuous schedule.
func triggerScheduleInterval(interval *filters.DailyScheduledInterval) string {
	if interval == nil {
		return ""
	}

	return interval.String()
}
