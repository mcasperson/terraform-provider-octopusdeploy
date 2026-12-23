package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type GitTriggerSchema struct{}

var _ EntitySchema = GitTriggerSchema{}

const GitTriggersDataSourceName = "git_triggers"

type GitTriggersDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	Name        types.String `tfsdk:"name"`
	PartialName types.String `tfsdk:"partial_name"`
	ProjectID   types.String `tfsdk:"project_id"`
	Skip        types.Int64  `tfsdk:"skip"`
	SpaceID     types.String `tfsdk:"space_id"`
	Take        types.Int64  `tfsdk:"take"`
	GitTriggers types.List   `tfsdk:"git_triggers"`
}

func (d GitTriggerSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages Git triggers in Octopus Deploy",
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"name":        GetNameResourceSchema(true),
			"description": GetDescriptionResourceSchema("Git trigger."),
			"space_id": util.ResourceString().
				Optional().
				Computed().
				Description("The space ID associated with this Git trigger. Octopus cannot move a trigger to another space, so changing this replaces the trigger.").
				Validators(stringvalidator.LengthAtLeast(1)).
				PlanModifiers(stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()).
				Build(),
			"project_id": util.ResourceString().
				Required().
				Description("The ID of the project to attach the trigger. Octopus cannot move a trigger to another project, so changing this replaces the trigger.").
				Validators(stringvalidator.LengthAtLeast(1)).
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"channel_id":  GetRequiredStringResourceSchema("The ID of the channel in which the release will be created if the action type is CreateRelease."),
			"sources":     GetSourcesAttributeSchema(),
			"is_disabled": GetOptionalBooleanResourceAttribute("Disables the trigger from being run when set.", false),
		},
	}
}

func GetSourcesAttributeSchema() datasourceSchema.ListNestedAttribute {
	return datasourceSchema.ListNestedAttribute{
		Required: true,
		NestedObject: datasourceSchema.NestedAttributeObject{
			Attributes: map[string]datasourceSchema.Attribute{
				"deployment_action_slug": util.DataSourceString().Required().Description("The deployment action slug.").Build(),
				"git_dependency_name":    util.DataSourceString().Required().Description("The git dependency name.").Build(),
				"include_file_paths": resourceSchema.ListAttribute{
					Required:    true,
					ElementType: types.StringType,
					Description: "The file paths to include.",
					Validators:  []validator.List{noNullListElementsValidator{}},
				},
				"exclude_file_paths": resourceSchema.ListAttribute{
					Required:    true,
					ElementType: types.StringType,
					Description: "The file paths to exclude.",
					Validators:  []validator.List{noNullListElementsValidator{}},
				},
			},
		},
	}
}

func (d GitTriggerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "This data source reads the Git triggers of a project.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose Git triggers are read. Git triggers are attached to a project, so this is required.",
				Required:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema("Git trigger", false),
			"take":     GetQueryTakeDatasourceSchema(),
			"git_triggers": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the Git triggers of the project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"description": GetReadonlyDescriptionDatasourceSchema("Git trigger"),
						"space_id":    GetSpaceIdDatasourceSchema("Git trigger", true),
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the trigger is attached to.",
							Computed:    true,
						},
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "Indicates that the trigger is disabled and will not run.",
							Computed:    true,
						},
						"channel_id": datasourceSchema.StringAttribute{
							Description: "The ID of the channel in which the release is created when the trigger fires.",
							Computed:    true,
						},
						"sources": datasourceSchema.ListNestedAttribute{
							Description: "The deployment actions whose Git dependencies start the trigger.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"deployment_action_slug": datasourceSchema.StringAttribute{
										Description: "The deployment action slug.",
										Computed:    true,
									},
									"git_dependency_name": datasourceSchema.StringAttribute{
										Description: "The git dependency name.",
										Computed:    true,
									},
									"include_file_paths": datasourceSchema.ListAttribute{
										Description: "The file paths to include.",
										Validators:  []validator.List{noNullListElementsValidator{}},
										ElementType: types.StringType,
										Computed:    true,
									},
									"exclude_file_paths": datasourceSchema.ListAttribute{
										Description: "The file paths to exclude.",
										Validators:  []validator.List{noNullListElementsValidator{}},
										ElementType: types.StringType,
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

// GitTriggerObjectType is the attribute type of a single element of the
// git_triggers list exposed by the data source.
func GitTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":          types.StringType,
		"name":        types.StringType,
		"description": types.StringType,
		"space_id":    types.StringType,
		"project_id":  types.StringType,
		"is_disabled": types.BoolType,
		"channel_id":  types.StringType,
		"sources":     types.ListType{ElemType: types.ObjectType{AttrTypes: GitTriggerSourceObjectType()}},
	}
}

// GitTriggerSourceObjectType is the attribute type of a single element of the
// sources list carried by a Git trigger. It is the same shape the resource
// writes, which is why the resource's own mapping can build the elements here.
func GitTriggerSourceObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"deployment_action_slug": types.StringType,
		"git_dependency_name":    types.StringType,
		"include_file_paths":     types.ListType{ElemType: types.StringType},
		"exclude_file_paths":     types.ListType{ElemType: types.StringType},
	}
}

type GitTriggerResourceModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	SpaceId     types.String `tfsdk:"space_id"`
	ProjectId   types.String `tfsdk:"project_id"`
	ChannelId   types.String `tfsdk:"channel_id"`
	Sources     types.List   `tfsdk:"sources"`
	IsDisabled  types.Bool   `tfsdk:"is_disabled"`

	ResourceModel
}
