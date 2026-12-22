package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type BuiltInTriggerSchema struct{}

var _ EntitySchema = BuiltInTriggerSchema{}

const BuiltInTriggersDataSourceName = "built_in_triggers"

type BuiltInTriggersDataSourceModel struct {
	ID              types.String `tfsdk:"id"`
	IDs             types.List   `tfsdk:"ids"`
	ProjectID       types.String `tfsdk:"project_id"`
	SpaceID         types.String `tfsdk:"space_id"`
	BuiltInTriggers types.List   `tfsdk:"built_in_triggers"`
}

func (r BuiltInTriggerSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages automatic release trigger based on new version of referenced package.",
		Attributes: map[string]resourceSchema.Attribute{
			"project_id": util.ResourceString().
				Description("The ID of the project the trigger will be attached to.").
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Required().
				Build(),
			"space_id": util.ResourceString().
				Description("Space ID of the associated project.").
				Optional().
				Computed().
				Build(),
			"channel_id": util.ResourceString().
				Description("The ID of the channel in which triggered release will be created.").
				Required().
				Build(),
			"release_creation_package_step_id": util.ResourceString().
				Description("The package step ID trigger will be listening.").
				Optional().
				Computed().
				Build(),
			"release_creation_package": resourceSchema.SingleNestedAttribute{
				Required:    true,
				Description: "Combination of deployment action and package references.",
				Attributes: map[string]resourceSchema.Attribute{
					"deployment_action": util.ResourceString().
						Description("Deployment action.").
						Optional().
						Build(),
					"package_reference": util.ResourceString().
						Description("Package reference.").
						Optional().
						Build(),
				},
			},
		},
	}
}

func (r BuiltInTriggerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "This data source reads the built-in trigger of a project, which creates a release when a new version of the package the project is versioned by appears. It is the setting the octopusdeploy_built_in_trigger resource manages, and is also reported as release_creation_strategy by the projects data source.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose built-in trigger is read. The trigger is a setting of the project, so this is required.",
				Required:    true,
			},
			"space_id": GetSpaceIdDatasourceSchema("built-in trigger", false),
			"built_in_triggers": datasourceSchema.ListNestedAttribute{
				Description: "The built-in trigger of the project. The list is empty while the project has no release creation strategy.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						// The project holds one release creation strategy, so the
						// trigger is identified by the project, which is what the
						// resource imports by as well.
						"id":         GetIdDatasourceSchema(true),
						"space_id":   GetSpaceIdDatasourceSchema("built-in trigger", true),
						"project_id": datasourceSchema.StringAttribute{Description: "The ID of the project the trigger belongs to.", Computed: true},
						"channel_id": datasourceSchema.StringAttribute{
							Description: "The ID of the channel in which the triggered release is created.",
							Computed:    true,
						},
						"release_creation_package_step_id": datasourceSchema.StringAttribute{
							Description: "The ID of the package step the trigger listens to.",
							Computed:    true,
						},
						"release_creation_package": datasourceSchema.SingleNestedAttribute{
							Description: "The combination of deployment action and package reference the trigger watches.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"deployment_action": datasourceSchema.StringAttribute{
									Description: "The deployment action the package is acquired by.",
									Computed:    true,
								},
								"package_reference": datasourceSchema.StringAttribute{
									Description: "The package reference the trigger watches.",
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

// BuiltInTriggerObjectType is the attribute type of a single element of the
// built_in_triggers list exposed by the data source.
func BuiltInTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                               types.StringType,
		"space_id":                         types.StringType,
		"project_id":                       types.StringType,
		"channel_id":                       types.StringType,
		"release_creation_package_step_id": types.StringType,
		"release_creation_package":         types.ObjectType{AttrTypes: ReleaseCreationPackageObjectType()},
	}
}

// ReleaseCreationPackageObjectType is the attribute type of the
// release_creation_package object of a built-in trigger.
func ReleaseCreationPackageObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"deployment_action": types.StringType,
		"package_reference": types.StringType,
	}
}

type BuiltInTriggerResourceModel struct {
	ProjectID                    types.String                `tfsdk:"project_id"`
	SpaceID                      types.String                `tfsdk:"space_id"`
	ChannelID                    types.String                `tfsdk:"channel_id"`
	ReleaseCreationPackageStepID types.String                `tfsdk:"release_creation_package_step_id"`
	ReleaseCreationPackage       ReleaseCreationPackageModel `tfsdk:"release_creation_package"`
}

type ReleaseCreationPackageModel struct {
	DeploymentAction types.String `tfsdk:"deployment_action"`
	PackageReference types.String `tfsdk:"package_reference"`
}
