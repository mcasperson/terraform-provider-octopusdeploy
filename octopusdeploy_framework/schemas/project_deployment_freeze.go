package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ProjectDeploymentFreezeSchema struct{}

func (d ProjectDeploymentFreezeSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"owner_id": resourceSchema.StringAttribute{
				Description: "The ID of the project the freeze belongs to. The freeze covers only this project. Octopus validates the scope against the stored owner, so changing it replaces the freeze.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^(?i:projects)-\d+$`), "must be a project ID such as Projects-1"),
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of the freeze, up to 200 characters. It is shown when a deployment is refused, and cannot be `all`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.UTF8LengthAtMost(200),
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be blank"),
					stringvalidator.NoneOfCaseInsensitive("all"),
				},
			},
			"start": GetDateTimeResourceSchema("The start time of the freeze, must be RFC3339 format. Octopus stores it as an instant and reports it in UTC; this resource keeps the offset it is written with. A recurring freeze repeats in that offset unless utc_offset_in_minutes is set, and cannot start before the year 1900. Must be earlier than end.", true),
			"end":   GetDateTimeResourceSchema("The end time of the freeze, must be RFC3339 format, and must be after start. When there is no recurring_schedule it must also be in the future. With a recurring_schedule it is the end of the first freeze, not of the schedule, and may have passed.", true),
			"environment_ids": resourceSchema.ListAttribute{
				Description: "The environment IDs the freeze covers for the owner project. At least one is required: Octopus accepts a freeze without them, but it then blocks nothing and the apply fails with an inconsistent result. Octopus keeps them in the order written, so reordering them is an update in place.",
				Required:    true,
				ElementType: types.StringType,
				Validators: []validator.List{
					NewEnvironmentIDsValidator(),
				},
			},
			"recurring_schedule": resourceSchema.SingleNestedAttribute{
				Optional: true,
				Validators: []validator.Object{
					NewRecurringScheduleValidator(),
				},
				Attributes: map[string]resourceSchema.Attribute{
					"type": resourceSchema.StringAttribute{
						Description: "Type of recurring schedule (Daily, Weekly, Monthly, Annually)",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("Daily", "Weekly", "Monthly", "Annually"),
						},
					},
					"unit": resourceSchema.Int64Attribute{
						Description: "How many days, weeks, months or years between occurrences: 1 to 31 for Daily, 1 to 12 for Monthly.",
						Required:    true,
						Validators: []validator.Int64{
							int64validator.AtLeast(1),
						},
					},
					"utc_offset_in_minutes": resourceSchema.Int64Attribute{
						Description: "The UTC offset in minutes in which the schedule repeats, from -840 to 840. It defaults to the offset written in start. Octopus does not follow daylight saving time, and answers the offset only as part of the next occurrence, so this resource keeps the configured value.",
						Optional:    true,
						Computed:    true,
						Validators: []validator.Int64{
							int64validator.Between(-maxFreezeOffsetMinutes, maxFreezeOffsetMinutes),
						},
					},
					"end_type": resourceSchema.StringAttribute{
						Description: "When the recurring schedule should end (Never, OnDate, AfterOccurrences)",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("Never", "OnDate", "AfterOccurrences"),
						},
					},
					"end_on_date": GetDateTimeResourceSchema("The date when the recurring schedule should end", false),
					"end_after_occurrences": resourceSchema.Int64Attribute{
						Description: "Number of occurrences after which the schedule should end. Required when end_type is AfterOccurrences.",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.AtLeast(1),
						},
					},
					"monthly_schedule_type": resourceSchema.StringAttribute{
						Description: "Type of monthly schedule (DayOfMonth, DateOfMonth)",
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.OneOf("DayOfMonth", "DateOfMonth"),
						},
					},
					"date_of_month": resourceSchema.StringAttribute{
						Description: "The date of the month for monthly schedules",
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
						Description: "List of days of the week for weekly schedules. Must follow order: Sunday, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday",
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

func (d ProjectDeploymentFreezeSchema) GetDatasourceSchema() datasourceSchema.Schema {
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
						"id": GetIdDatasourceSchema(true),
						"owner_id": datasourceSchema.StringAttribute{
							Optional:    false,
							Computed:    true,
							Description: "The Owner ID of the freeze.",
						},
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
									Description: "Type of recurring schedule (OnceDaily, DaysPerWeek, DaysPerMonth, Annually)",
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
									Description: "List of days of the week for weekly schedules",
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

var _ EntitySchema = &ProjectDeploymentFreezeSchema{}
