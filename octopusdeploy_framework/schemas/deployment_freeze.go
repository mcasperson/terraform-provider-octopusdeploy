package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type DeploymentFreezeSchema struct{}

func (d DeploymentFreezeSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Blocks deployments in one window of time, optionally repeated on a recurring schedule. The freeze is not scoped here - " +
			"`octopusdeploy_deployment_freeze_project` and `octopusdeploy_deployment_freeze_tenant` add scopes to it - and an unscoped freeze " +
			"covers the whole space. Requires Octopus Server 2025.1 or later.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":   GetIdResourceSchema(),
			"name": GetNameResourceSchema(true),
			"start": GetDateTimeResourceSchema("The start time of the freeze, must be RFC3339 format. Octopus stores it as an instant and reports "+
				"it in UTC; this resource keeps the offset it is written with. Must be earlier than end.", true),
			"end": GetDateTimeResourceSchema("The end time of the freeze, must be RFC3339 format, and must be after start. When there is no "+
				"recurring_schedule it must also be in the future; a recurring freeze may hold a window that has already passed, because the "+
				"schedule repeats it.", true),
			"recurring_schedule": resourceSchema.SingleNestedAttribute{
				Description: "Repeats the window on a schedule. Octopus turns it into a cron expression, so a schedule that cannot be parsed is " +
					"refused with the cron text rather than a field message. Removing the block clears the schedule from the freeze.",
				Optional: true,
				Validators: []validator.Object{
					NewRecurringScheduleValidator(),
				},
				Attributes: map[string]resourceSchema.Attribute{
					"type": resourceSchema.StringAttribute{
						Description: "Type of recurring schedule (Daily, Weekly, Monthly, Annually). Any other value is refused while Octopus " +
							"deserializes the request: 'Type `OnceDaily` does not map to a known type. Valid values: Daily, Weekly, Monthly, Annually'",
						Required: true,
						Validators: []validator.String{
							stringvalidator.OneOf("Daily", "Weekly", "Monthly", "Annually"),
						},
					},
					"unit": resourceSchema.Int64Attribute{
						Description: "How many days, weeks, months or years between occurrences. Must be at least 1 - Octopus builds a cron " +
							"expression from it and refuses 0 and negative values with the cron text, e.g. 'Steps = 0 is out of bounds for <Day> field'.",
						Required: true,
						Validators: []validator.Int64{
							int64validator.AtLeast(1),
						},
					},
					"utc_offset_in_minutes": resourceSchema.Int64Attribute{
						Description: "The UTC offset in minutes whose calendar the schedule repeats on. Octopus stores it but never returns it - every " +
							"read answers 0 - so this resource keeps the value it is given rather than reading it back. When it is omitted the " +
							"offset written in start is used, which fixes the schedule until it is set explicitly. It is the frame in which a " +
							"weekly or monthly schedule names its day: a window of 22:00-23:00 UTC with days_of_week Sunday recurs on " +
							"2030-03-03T22:00:00Z at offset 0 but on 2030-03-02T22:00:00Z at offset 600.",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseStateForUnknown(),
						},
					},
					"end_type": resourceSchema.StringAttribute{
						Description: "When the recurring schedule should end (Never, OnDate, AfterOccurrences). OnDate needs end_on_date and " +
							"AfterOccurrences needs end_after_occurrences.",
						Required: true,
						Validators: []validator.String{
							stringvalidator.OneOf("Never", "OnDate", "AfterOccurrences"),
						},
					},
					"end_on_date": GetDateTimeResourceSchema("The date when the recurring schedule should end; required when end_type is OnDate, "+
						"because Octopus accepts the combination and the schedule then never produces an occurrence. Octopus answers it in UTC and "+
						"this resource keeps the offset it is written with; it is ignored under end_type Never.", false),
					"end_after_occurrences": resourceSchema.Int64Attribute{
						Description: "Number of occurrences after which the schedule should end; required when end_type is AfterOccurrences, which " +
							"Octopus otherwise refuses with 'Nullable object must have a value.'",
						Optional: true,
						Validators: []validator.Int64{
							int64validator.AtLeast(1),
						},
					},
					"monthly_schedule_type": resourceSchema.StringAttribute{
						Description: "Type of monthly schedule (DayOfMonth, DateOfMonth); required for a Monthly schedule, which Octopus otherwise " +
							"refuses with 'Please set a specific date of the month for the scheduled trigger to execute'",
						Optional: true,
						Validators: []validator.String{
							stringvalidator.OneOf("DayOfMonth", "DateOfMonth"),
						},
					},
					"date_of_month": resourceSchema.StringAttribute{
						Description: "The day of the month for DateOfMonth schedules, 1 to 31. Octopus refuses anything higher with 'Value for Day filter exceeded maximum value of 31'.",
						Optional:    true,
					},
					"day_number_of_month": resourceSchema.StringAttribute{
						Description: "Specifies which weekday position in the month. Valid values: 1 (First), 2 (Second), 3 (Third), 4 (Fourth), L (Last). Used with day_of_week",
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("1", "2", "3", "4", "L"),
						},
					},
					"days_of_week": resourceSchema.ListAttribute{
						Description: "Days of the week for a Weekly schedule; required, and Octopus refuses an empty or unknown list with 'Please select at least one day of the week to schedule continuous trigger execution.'. Octopus keeps these as one flag set and answers them in the canonical order Sunday, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday whatever order they are written in, so they must be written in that order here.",
						Optional:    true,
						ElementType: types.StringType,
						Validators: []validator.List{
							NewDaysOfWeekValidator(),
						},
					},
					"day_of_week": resourceSchema.StringAttribute{
						Description: "The day of the week for monthly schedules when using DayOfMonth type",
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"),
						},
					},
				},
			},
		},
	}
}

func (d DeploymentFreezeSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about deployment freezes",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of project IDs",
				ElementType: types.StringType,
				Optional:    true,
			},
			"tenant_ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of tenant IDs",
				ElementType: types.StringType,
				Optional:    true,
			},
			"environment_ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of environment IDs",
				ElementType: types.StringType,
				Optional:    true,
			},
			"include_complete": GetBooleanDatasourceAttribute("Include deployment freezes that completed, default is true", true),
			"status": datasourceSchema.StringAttribute{
				Description: "Filter by the status of the deployment freeze, value values are Expired, Active, Scheduled (case-insensitive)",
				Optional:    true,
			},
			"deployment_freezes": datasourceSchema.ListNestedAttribute{
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":   GetIdDatasourceSchema(true),
						"name": GetReadonlyNameDatasourceSchema(),
						"start": datasourceSchema.StringAttribute{
							Description: "The start time of the freeze",
							Optional:    false,
							Computed:    true,
						},
						"end": datasourceSchema.StringAttribute{
							Description: "The end time of the freeze",
							Optional:    false,
							Computed:    true,
						},
						"project_environment_scope": datasourceSchema.MapAttribute{
							ElementType: types.ListType{ElemType: types.StringType},
							Description: "The project environment scope of the deployment freeze",
							Optional:    false,
							Computed:    true,
						},
						"tenant_project_environment_scope": datasourceSchema.ListNestedAttribute{
							Description: "The tenant project environment scope of the deployment freeze",
							Optional:    false,
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"tenant_id": datasourceSchema.StringAttribute{
										Description: "The tenant ID",
										Computed:    true,
									},
									"project_id": datasourceSchema.StringAttribute{
										Description: "The project ID",
										Computed:    true,
									},
									"environment_id": datasourceSchema.StringAttribute{
										Description: "The environment ID",
										Computed:    true,
									},
								},
							},
						},
						"recurring_schedule": datasourceSchema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]datasourceSchema.Attribute{
								"type": datasourceSchema.StringAttribute{
									Description: "Type of recurring schedule (Daily, Weekly, Monthly, Annually)",
									Computed:    true,
								},
								"unit": datasourceSchema.Int64Attribute{
									Description: "The unit value for the schedule",
									Computed:    true,
								},
								"end_type": datasourceSchema.StringAttribute{
									Description: "When the recurring schedule should end (Never, OnDate, AfterOccurrences)",
									Computed:    true,
								},
								"end_on_date": datasourceSchema.StringAttribute{
									Description: "The date when the recurring schedule should end",
									Computed:    true,
								},
								"end_after_occurrences": datasourceSchema.Int64Attribute{
									Description: "Number of occurrences after which the schedule should end",
									Computed:    true,
								},
								"monthly_schedule_type": datasourceSchema.StringAttribute{
									Description: "Type of monthly schedule (DayOfMonth, DateOfMonth)",
									Computed:    true,
								},
								"date_of_month": datasourceSchema.StringAttribute{
									Description: "The date of the month for monthly schedules",
									Computed:    true,
								},
								"day_number_of_month": datasourceSchema.StringAttribute{
									Description: "The day number of the month for monthly schedules",
									Computed:    true,
								},
								"days_of_week": datasourceSchema.ListAttribute{
									Description: "List of days of the week for weekly schedules, in the canonical order Sunday through Saturday",
									Computed:    true,
									ElementType: types.StringType,
								},
								"day_of_week": datasourceSchema.StringAttribute{
									Description: "The day of the week for monthly schedules",
									Computed:    true,
								},
							},
						},
					},
				},
				Computed: true,
			},
		},
	}
}

var _ EntitySchema = &DeploymentFreezeSchema{}
