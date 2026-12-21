package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const InsightsReportResourceDescription = "insights report"

const (
	InsightsReportResourceName   = "insights_report"
	InsightsReportDataSourceName = "insights_reports"
)

// InsightsReportTenantModes are the values accepted by the report's TenantMode
// property. Untenanted reports reject tenant IDs and tenant tags.
var InsightsReportTenantModes = []string{"Untenanted", "Tenanted", "TenantedAndUntenanted"}

type InsightsReportEnvironmentGroupModel struct {
	Name           types.String `tfsdk:"name"`
	EnvironmentIDs types.List   `tfsdk:"environment_ids"`
}

type InsightsReportResourceModel struct {
	AllTenants        types.Bool                            `tfsdk:"all_tenants"`
	ChannelIDs        types.List                            `tfsdk:"channel_ids"`
	Description       types.String                          `tfsdk:"description"`
	EnvironmentGroups []InsightsReportEnvironmentGroupModel `tfsdk:"environment_groups"`
	Name              types.String                          `tfsdk:"name"`
	ProjectGroupIDs   types.List                            `tfsdk:"project_group_ids"`
	ProjectIDs        types.List                            `tfsdk:"project_ids"`
	SpaceID           types.String                          `tfsdk:"space_id"`
	TenantIDs         types.List                            `tfsdk:"tenant_ids"`
	TenantMode        types.String                          `tfsdk:"tenant_mode"`
	TenantTags        types.List                            `tfsdk:"tenant_tags"`
	TimeZone          types.String                          `tfsdk:"time_zone"`

	ResourceModel
}

type InsightsReportsDataSourceModel struct {
	ID              types.String `tfsdk:"id"`
	IDs             types.List   `tfsdk:"ids"`
	Name            types.String `tfsdk:"name"`
	PartialName     types.String `tfsdk:"partial_name"`
	Skip            types.Int64  `tfsdk:"skip"`
	SpaceID         types.String `tfsdk:"space_id"`
	Take            types.Int64  `tfsdk:"take"`
	InsightsReports types.List   `tfsdk:"insights_reports"`
}

type InsightsReportSchema struct{}

var _ EntitySchema = InsightsReportSchema{}

func (i InsightsReportSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(InsightsReportResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"description": GetDescriptionResourceSchema(InsightsReportResourceDescription),
			"name":        GetNameResourceSchema(true),
			"all_tenants": resourceSchema.BoolAttribute{
				Description: "Whether the report includes every tenant in the space. Only applies when `tenant_mode` is not `Untenanted`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"channel_ids": resourceSchema.ListAttribute{
				Description: "The channels the report is limited to. An empty list includes every channel in the space.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"environment_groups": resourceSchema.ListNestedAttribute{
				Description: "The environment groups the report aggregates deployments over. Environments may only appear in one group.",
				Optional:    true,
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"name": resourceSchema.StringAttribute{
							Description: "The name of the environment group. Must be unique within the report.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"environment_ids": resourceSchema.ListAttribute{
							Description: "The environments that belong to this environment group.",
							Required:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
			"project_group_ids": resourceSchema.ListAttribute{
				Description: "The project groups the report is limited to. An empty list includes every project group in the space.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"project_ids": resourceSchema.ListAttribute{
				Description: "The projects the report is limited to. An empty list includes every project in the space.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"space_id": GetSpaceIdResourceSchema(InsightsReportResourceDescription),
			"tenant_ids": resourceSchema.ListAttribute{
				Description: "The tenants the report is limited to. Not permitted when `tenant_mode` is `Untenanted`.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"tenant_mode": resourceSchema.StringAttribute{
				Description: "The kind of deployments included in the report. Valid values are `Untenanted`, `Tenanted` or `TenantedAndUntenanted`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("Untenanted"),
				Validators: []validator.String{
					stringvalidator.OneOf(InsightsReportTenantModes...),
				},
			},
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "The tenant tags the report is limited to. Not permitted when `tenant_mode` is `Untenanted`.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"time_zone": resourceSchema.StringAttribute{
				Description: "The time zone report dates are grouped by. Must be a time zone ID reported by `GET /api/serverstatus/timezones`; Octopus normalises the value it stores, so use the reported ID to avoid a permanent difference.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("UTC"),
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

func (i InsightsReportSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(InsightsReportResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema(InsightsReportResourceDescription, false),
			"take":         GetQueryTakeDatasourceSchema(),
			"insights_reports": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing insights reports.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"description": GetReadonlyDescriptionDatasourceSchema(InsightsReportResourceDescription),
						"name":        GetReadonlyNameDatasourceSchema(),
						"all_tenants": datasourceSchema.BoolAttribute{
							Description: "Whether the report includes every tenant in the space.",
							Computed:    true,
						},
						"channel_ids": datasourceSchema.ListAttribute{
							Description: "The channels the report is limited to.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"environment_groups": datasourceSchema.ListNestedAttribute{
							Description: "The environment groups the report aggregates deployments over.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"name": datasourceSchema.StringAttribute{
										Description: "The name of the environment group.",
										Computed:    true,
									},
									"environment_ids": datasourceSchema.ListAttribute{
										Description: "The environments that belong to this environment group.",
										Computed:    true,
										ElementType: types.StringType,
									},
								},
							},
						},
						"project_group_ids": datasourceSchema.ListAttribute{
							Description: "The project groups the report is limited to.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"project_ids": datasourceSchema.ListAttribute{
							Description: "The projects the report is limited to.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + InsightsReportResourceDescription + ".",
							Computed:    true,
						},
						"tenant_ids": datasourceSchema.ListAttribute{
							Description: "The tenants the report is limited to.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"tenant_mode": datasourceSchema.StringAttribute{
							Description: "The kind of deployments included in the report.",
							Computed:    true,
						},
						"tenant_tags": datasourceSchema.ListAttribute{
							Description: "The tenant tags the report is limited to.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"time_zone": datasourceSchema.StringAttribute{
							Description: "The time zone report dates are grouped by.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// InsightsReportEnvironmentGroupObjectType is the attribute type of a single
// element of the environment_groups list.
func InsightsReportEnvironmentGroupObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"name":            types.StringType,
		"environment_ids": types.ListType{ElemType: types.StringType},
	}
}

// InsightsReportObjectType is the attribute type of a single element of the
// insights_reports list exposed by the data source.
func InsightsReportObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                 types.StringType,
		"all_tenants":        types.BoolType,
		"channel_ids":        types.ListType{ElemType: types.StringType},
		"description":        types.StringType,
		"environment_groups": types.ListType{ElemType: types.ObjectType{AttrTypes: InsightsReportEnvironmentGroupObjectType()}},
		"name":               types.StringType,
		"project_group_ids":  types.ListType{ElemType: types.StringType},
		"project_ids":        types.ListType{ElemType: types.StringType},
		"space_id":           types.StringType,
		"tenant_ids":         types.ListType{ElemType: types.StringType},
		"tenant_mode":        types.StringType,
		"tenant_tags":        types.ListType{ElemType: types.StringType},
		"time_zone":          types.StringType,
	}
}
