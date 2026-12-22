package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ProjectScheduledTriggerSchema struct{}

var _ EntitySchema = ProjectScheduledTriggerSchema{}

const ProjectScheduledTriggersDataSourceName = "project_scheduled_triggers"

type ProjectScheduledTriggersDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	Name        types.String `tfsdk:"name"`
	PartialName types.String `tfsdk:"partial_name"`
	ProjectID   types.String `tfsdk:"project_id"`
	Skip        types.Int64  `tfsdk:"skip"`
	SpaceID     types.String `tfsdk:"space_id"`
	Take        types.Int64  `tfsdk:"take"`
	Scheduled   types.List   `tfsdk:"project_scheduled_triggers"`
}

// GetResourceSchema is empty because scheduled triggers are managed by the
// octopusdeploy_project_scheduled_trigger resource of the legacy provider; only
// the read side is offered here.
func (p ProjectScheduledTriggerSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{}
}

func (p ProjectScheduledTriggerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "This data source reads the scheduled triggers of a project, which run on a schedule rather than in response to an event.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose scheduled triggers are read. These triggers are attached to a project, so this is required.",
				Required:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema("scheduled trigger", false),
			"take":     GetQueryTakeDatasourceSchema(),
			"project_scheduled_triggers": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the scheduled triggers of the project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"description": GetReadonlyDescriptionDatasourceSchema("scheduled trigger"),
						"space_id":    GetSpaceIdDatasourceSchema("scheduled trigger", true),
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the trigger is attached to.",
							Computed:    true,
						},
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "Indicates that the trigger is disabled and will not run.",
							Computed:    true,
						},
						"channel_id": datasourceSchema.StringAttribute{
							Description: "The ID of the channel used when the trigger creates a release.",
							Computed:    true,
						},
						"tenant_ids": datasourceSchema.ListAttribute{
							Description: "The IDs of the tenants the trigger deploys to.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"timezone": datasourceSchema.StringAttribute{
							Description: "The timezone the schedule is expressed in.",
							Computed:    true,
						},
						"deploy_latest_release_action": datasourceSchema.SingleNestedAttribute{
							Description: "The action of a trigger that deploys the latest release. Null for a trigger that does something else.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"source_environment_id": datasourceSchema.StringAttribute{
									Description: "The ID of the environment the release to deploy is selected from.",
									Computed:    true,
								},
								"destination_environment_id": datasourceSchema.StringAttribute{
									Description: "The ID of the environment the release is deployed to.",
									Computed:    true,
								},
								"should_redeploy": datasourceSchema.BoolAttribute{
									Description: "Indicates that the trigger deploys even when the environment is already up to date.",
									Computed:    true,
								},
							},
						},
						"deploy_new_release_action": datasourceSchema.SingleNestedAttribute{
							Description: "The action of a trigger that deploys a new release. Null for a trigger that does something else.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"destination_environment_id": datasourceSchema.StringAttribute{
									Description: "The ID of the environment the release is deployed to.",
									Computed:    true,
								},
								"git_reference": datasourceSchema.StringAttribute{
									Description: "The git reference the release is created from.",
									Computed:    true,
								},
							},
						},
						"run_runbook_action": datasourceSchema.SingleNestedAttribute{
							Description: "The action of a trigger that runs a runbook. Null for a trigger that does something else.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"runbook_id": datasourceSchema.StringAttribute{
									Description: "The ID of the runbook to run.",
									Computed:    true,
								},
								"target_environment_ids": datasourceSchema.ListAttribute{
									Description: "The IDs of the environments the runbook runs in.",
									ElementType: types.StringType,
									Computed:    true,
								},
							},
						},
						"once_daily_schedule": datasourceSchema.SingleNestedAttribute{
							Description: "The schedule of a trigger that runs once a day. Null for a trigger on another schedule.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"start_time": datasourceSchema.StringAttribute{
									Description: "The time of day the trigger runs, without a timezone.",
									Computed:    true,
								},
								"days_of_week": datasourceSchema.ListAttribute{
									Description: "The days of the week the trigger runs on.",
									ElementType: types.StringType,
									Computed:    true,
								},
							},
						},
						"continuous_daily_schedule": datasourceSchema.SingleNestedAttribute{
							Description: "The schedule of a trigger that runs repeatedly during part of a day. Null for a trigger on another schedule.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"interval": datasourceSchema.StringAttribute{
									Description: "How often the trigger runs, one of 'OnceDaily', 'OnceHourly' or 'OnceEveryMinute'.",
									Computed:    true,
								},
								"hour_interval": datasourceSchema.Int64Attribute{
									Description: "How many hours pass between runs, when the interval is 'OnceHourly'.",
									Computed:    true,
								},
								"minute_interval": datasourceSchema.Int64Attribute{
									Description: "How many minutes pass between runs, when the interval is 'OnceEveryMinute'.",
									Computed:    true,
								},
								"run_after": datasourceSchema.StringAttribute{
									Description: "The time of day the trigger starts running, without a timezone.",
									Computed:    true,
								},
								"run_until": datasourceSchema.StringAttribute{
									Description: "The time of day the trigger stops running, without a timezone.",
									Computed:    true,
								},
								"days_of_week": datasourceSchema.ListAttribute{
									Description: "The days of the week the trigger runs on.",
									ElementType: types.StringType,
									Computed:    true,
								},
							},
						},
						"days_per_month_schedule": datasourceSchema.SingleNestedAttribute{
							Description: "The schedule of a trigger that runs on days of the month. Null for a trigger on another schedule.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"start_time": datasourceSchema.StringAttribute{
									Description: "The time of day the trigger runs, without a timezone.",
									Computed:    true,
								},
								"monthly_schedule_type": datasourceSchema.StringAttribute{
									Description: "Which day of the month the trigger runs on, one of 'DateOfMonth' or 'DayOfMonth'.",
									Computed:    true,
								},
								"date_of_month": datasourceSchema.StringAttribute{
									Description: "The date of the month the trigger runs on, a number from 1 to 31 or 'L' for the last day.",
									Computed:    true,
								},
								"day_number_of_month": datasourceSchema.StringAttribute{
									Description: "Which occurrence of the weekday the trigger runs on, a number from 1 to 4 or 'L' for the last occurrence.",
									Computed:    true,
								},
								"day_of_week": datasourceSchema.StringAttribute{
									Description: "The weekday the trigger runs on.",
									Computed:    true,
								},
							},
						},
						"cron_expression_schedule": datasourceSchema.SingleNestedAttribute{
							Description: "The schedule of a trigger described by a cron expression. Null for a trigger on another schedule.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"cron_expression": datasourceSchema.StringAttribute{
									Description: "The cron expression the trigger runs on.",
									Computed:    true,
								},
							},
						},
					},
				},
			},
		},
	}
}

// ProjectScheduledTriggerObjectType is the attribute type of a single element of
// the project_scheduled_triggers list. A scheduled trigger carries exactly one
// action and exactly one schedule, so the other objects of each group are null.
func ProjectScheduledTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                           types.StringType,
		"name":                         types.StringType,
		"description":                  types.StringType,
		"space_id":                     types.StringType,
		"project_id":                   types.StringType,
		"is_disabled":                  types.BoolType,
		"channel_id":                   types.StringType,
		"tenant_ids":                   types.ListType{ElemType: types.StringType},
		"timezone":                     types.StringType,
		"deploy_latest_release_action": types.ObjectType{AttrTypes: DeployLatestReleaseActionObjectType()},
		"deploy_new_release_action":    types.ObjectType{AttrTypes: DeployNewReleaseActionObjectType()},
		"run_runbook_action":           types.ObjectType{AttrTypes: RunRunbookActionObjectType()},
		"once_daily_schedule":          types.ObjectType{AttrTypes: OnceDailyScheduleObjectType()},
		"continuous_daily_schedule":    types.ObjectType{AttrTypes: ContinuousDailyScheduleObjectType()},
		"days_per_month_schedule":      types.ObjectType{AttrTypes: DaysPerMonthScheduleObjectType()},
		"cron_expression_schedule":     types.ObjectType{AttrTypes: CronExpressionScheduleObjectType()},
	}
}

func DeployLatestReleaseActionObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"source_environment_id":      types.StringType,
		"destination_environment_id": types.StringType,
		"should_redeploy":            types.BoolType,
	}
}

func DeployNewReleaseActionObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"destination_environment_id": types.StringType,
		"git_reference":              types.StringType,
	}
}

func OnceDailyScheduleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"start_time":   types.StringType,
		"days_of_week": types.ListType{ElemType: types.StringType},
	}
}

func ContinuousDailyScheduleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"interval":        types.StringType,
		"hour_interval":   types.Int64Type,
		"minute_interval": types.Int64Type,
		"run_after":       types.StringType,
		"run_until":       types.StringType,
		"days_of_week":    types.ListType{ElemType: types.StringType},
	}
}

func DaysPerMonthScheduleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"start_time":            types.StringType,
		"monthly_schedule_type": types.StringType,
		"date_of_month":         types.StringType,
		"day_number_of_month":   types.StringType,
		"day_of_week":           types.StringType,
	}
}

func CronExpressionScheduleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"cron_expression": types.StringType,
	}
}
