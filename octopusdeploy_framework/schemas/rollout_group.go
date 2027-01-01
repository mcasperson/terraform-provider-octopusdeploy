package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const RolloutGroupResourceDescription = "rollout group"

const (
	RolloutGroupResourceName   = "rollout_group"
	RolloutGroupDataSourceName = "rollout_groups"
)

// RolloutGroupMaxLength is the longest name Octopus accepts for a rollout
// group.
const RolloutGroupMaxLength = 200

type RolloutGroupResourceModel struct {
	Name         types.String `tfsdk:"name"`
	ProjectID    types.String `tfsdk:"project_id"`
	SpaceID      types.String `tfsdk:"space_id"`
	FeatureFlags types.List   `tfsdk:"feature_flags"`

	ResourceModel
}

type RolloutGroupsDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	IDs           types.List   `tfsdk:"ids"`
	Name          types.String `tfsdk:"name"`
	PartialName   types.String `tfsdk:"partial_name"`
	ProjectID     types.String `tfsdk:"project_id"`
	Skip          types.Int64  `tfsdk:"skip"`
	SpaceID       types.String `tfsdk:"space_id"`
	Take          types.Int64  `tfsdk:"take"`
	RolloutGroups types.List   `tfsdk:"rollout_groups"`
}

type RolloutGroupSchema struct{}

var _ EntitySchema = RolloutGroupSchema{}

func (r RolloutGroupSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(RolloutGroupResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description: "The space ID associated with this " + RolloutGroupResourceDescription + ". Octopus resolves it ignoring case, so the case is kept as configured; an empty or padded value is refused while planning.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					rolloutGroupSpaceIDValidator{},
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The ID of the project the rollout group belongs to. A rollout group cannot move between projects, so changing this replaces it. Octopus resolves it ignoring case, so the case is kept as configured; an empty or padded value is refused while planning.",
				Required:    true,
				Validators: []validator.String{
					rolloutGroupProjectIDValidator{},
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of the rollout group. Octopus compares names case-insensitively within a project, and refuses a second group whose name matches one the project already holds. Octopus trims the name as it stores it and refuses names containing `/`, `{` or `}` or made only of dots; padded, blank and such names are refused while planning.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, RolloutGroupMaxLength),
					rolloutGroupNameValidator{},
				},
			},
			"feature_flags": resourceSchema.ListNestedAttribute{
				Description: "The feature flags that are currently assigned to this rollout group. Octopus derives the membership from the flags rather than from the group, so a group created in the same apply as the flag that names it reports that flag once it has been refreshed. Renaming the group leaves the flags assigned; Octopus refuses to delete a group that any of them still uses.",
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID of the feature flag, which is the value its `rollout_group_id` attribute is set to.",
							Computed:    true,
						},
						"name": resourceSchema.StringAttribute{
							Description: "The name of the feature flag.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (r RolloutGroupSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(RolloutGroupResourceDescription + "s of a project"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema(RolloutGroupResourceDescription, false),
			"take":         GetQueryTakeDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose rollout groups are read. Rollout groups are scoped to a project, so this is required.",
				Required:    true,
			},
			"rollout_groups": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the rollout groups of a project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id": GetIdDatasourceSchema(true),
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + RolloutGroupResourceDescription + ".",
							Computed:    true,
						},
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the rollout group belongs to.",
							Computed:    true,
						},
						"name": GetReadonlyNameDatasourceSchema(),
						"feature_flags": datasourceSchema.ListNestedAttribute{
							Description: "The feature flags that are currently assigned to the rollout group.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"id": datasourceSchema.StringAttribute{
										Description: "The ID of the feature flag.",
										Computed:    true,
									},
									"name": datasourceSchema.StringAttribute{
										Description: "The name of the feature flag.",
										Computed:    true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// RolloutGroupFeatureFlagObjectType is the attribute type of a single element
// of the feature_flags list carried by a rollout group.
func RolloutGroupFeatureFlagObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":   types.StringType,
		"name": types.StringType,
	}
}

// RolloutGroupObjectType is the attribute type of a single element of the
// rollout_groups list exposed by the data source.
func RolloutGroupObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":            types.StringType,
		"space_id":      types.StringType,
		"project_id":    types.StringType,
		"name":          types.StringType,
		"feature_flags": types.ListType{ElemType: types.ObjectType{AttrTypes: RolloutGroupFeatureFlagObjectType()}},
	}
}
