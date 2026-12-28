package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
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
	AllTenants        types.Bool   `tfsdk:"all_tenants"`
	ChannelIDs        types.List   `tfsdk:"channel_ids"`
	Description       types.String `tfsdk:"description"`
	EnvironmentGroups types.List   `tfsdk:"environment_groups"`
	Name              types.String `tfsdk:"name"`
	ProjectGroupIDs   types.List   `tfsdk:"project_group_ids"`
	ProjectIDs        types.List   `tfsdk:"project_ids"`
	SpaceID           types.String `tfsdk:"space_id"`
	TenantIDs         types.List   `tfsdk:"tenant_ids"`
	TenantMode        types.String `tfsdk:"tenant_mode"`
	TenantTags        types.List   `tfsdk:"tenant_tags"`
	TimeZone          types.String `tfsdk:"time_zone"`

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

// GetInsightsReportNameResourceSchema is the report name: required, and refused
// while planning for the shapes Octopus trims or refuses with a message a
// client cannot act on.
func GetInsightsReportNameResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The name of the report. Octopus trims the surrounding white space as it stores it, refuses a blank name, one longer than 200 characters and the name `all` in any case, and treats names as unique per space ignoring case, so the provider refuses all of those while planning.",
		Required:    true,
		Validators: []validator.String{
			insightsReportNameValidator{},
		},
	}
}

// GetInsightsReportDescriptionResourceSchema is the report description: optional,
// and refused while planning for the shapes Octopus trims or cannot store.
func GetInsightsReportDescriptionResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The description of the report. Octopus trims the surrounding white space as it stores it, so the provider refuses a padded description while planning. Octopus validates the length against 10240 characters but its database column holds 1000, so longer descriptions fail with a SQL truncation error and are refused while planning.",
		Optional:    true,
		Computed:    true,
		Default:     stringdefault.StaticString(""),
		Validators: []validator.String{
			insightsReportDescriptionValidator{},
		},
	}
}

func (i InsightsReportSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(InsightsReportResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"description": GetInsightsReportDescriptionResourceSchema(),
			"name":        GetInsightsReportNameResourceSchema(),
			"all_tenants": resourceSchema.BoolAttribute{
				Description: "Whether the report includes every tenant in the space. Octopus ignores `tenant_ids` and `tenant_tags` when this is on, and the provider refuses that combination while planning, so the two are alternatives. Only applies when `tenant_mode` is not `Untenanted`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"channel_ids": resourceSchema.ListAttribute{
				Description: "The channels the report is limited to. An empty list includes every channel in the space. Octopus normalises each ID to the capitalisation it stores, and the provider keeps the configured one so a plan stays empty. Deleting a channel removes its ID from every report that holds it.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"environment_groups": resourceSchema.ListNestedAttribute{
				Description: "The environment groups the report aggregates deployments over. Octopus refuses an environment that appears in more than one group (with 'Environments can not be added to multiple groups.') and silently collapses a repeated environment within a group, so the provider refuses both while planning. Group names must be unique within the report, ignoring case. Octopus keeps the surrounding white space of a group name as written.",
				Optional:    true,
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"name": resourceSchema.StringAttribute{
							Description: "The name of the environment group. Must be unique within the report, ignoring case. Unlike the report name, Octopus keeps the surrounding white space of this name as written, so padding is allowed.",
							Required:    true,
							Validators: []validator.String{
								insightsReportEnvironmentGroupNameValidator{},
							},
						},
						"environment_ids": resourceSchema.ListAttribute{
							Description: "The environments that belong to this environment group. An environment may only appear in one group of the report, and repeating it here is refused while planning because Octopus silently collapses it.",
							Required:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
			"project_group_ids": resourceSchema.ListAttribute{
				Description: "The project groups the report is limited to. An empty list includes every project group in the space. Octopus normalises each ID to the capitalisation it stores, and the provider keeps the configured one so a plan stays empty. Deleting a project group removes its ID from every report that holds it.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"project_ids": resourceSchema.ListAttribute{
				Description: "The projects the report is limited to. An empty list includes every project in the space. Octopus normalises each ID to the capitalisation it stores, and the provider keeps the configured one so a plan stays empty. Deleting a project removes its ID from every report that holds it.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space that holds the report, such as `Spaces-1`. Defaults to the space of the provider. Octopus cannot move a report between spaces, so changing it replaces the report.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"tenant_ids": resourceSchema.ListAttribute{
				Description: "The tenants the report is limited to. Not permitted when `tenant_mode` is `Untenanted`, and ignored (refused while planning) when `all_tenants` is on. Octopus normalises each ID to the capitalisation it stores, and the provider keeps the configured one so a plan stays empty. Deleting a tenant removes its ID from every report that holds it.",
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
				Description: "The tenant tags the report is limited to, as `<tag set name>/<tag name>`. Not permitted when `tenant_mode` is `Untenanted`, and ignored (refused while planning) when `all_tenants` is on. Octopus resolves each tag to its canonical name and answers the tag set's own spelling; the provider keeps the configured one so a plan stays empty. A tag a report holds cannot be deleted from its tag set until the report no longer names it.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"time_zone": resourceSchema.StringAttribute{
				Description: "The time zone report dates are grouped by. Octopus stores the Windows time zone ID and answers a normalised form of it: an alias such as `utc` becomes `UTC` and an IANA name such as `Australia/Sydney` becomes its Windows equivalent (`AUS Eastern Standard Time`), so either ends with 'Provider produced inconsistent result after apply'. The provider refuses a value the server does not report from `GET /api/serverstatus/timezones` while planning. `UTC` is always a valid value.",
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
