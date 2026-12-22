package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ProjectDeploymentTargetTriggerSchema struct{}

var _ EntitySchema = ProjectDeploymentTargetTriggerSchema{}

const ProjectDeploymentTargetTriggersDataSourceName = "project_deployment_target_triggers"

type ProjectDeploymentTargetTriggersDataSourceModel struct {
	ID             types.String `tfsdk:"id"`
	IDs            types.List   `tfsdk:"ids"`
	Name           types.String `tfsdk:"name"`
	PartialName    types.String `tfsdk:"partial_name"`
	ProjectID      types.String `tfsdk:"project_id"`
	Skip           types.Int64  `tfsdk:"skip"`
	SpaceID        types.String `tfsdk:"space_id"`
	Take           types.Int64  `tfsdk:"take"`
	TriggerTargets types.List   `tfsdk:"project_deployment_target_triggers"`
}

// GetResourceSchema is empty because deployment target triggers are managed by
// the octopusdeploy_project_deployment_target_trigger resource of the legacy
// provider; only the read side is offered here.
func (p ProjectDeploymentTargetTriggerSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{}
}

func (p ProjectDeploymentTargetTriggerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "This data source reads the deployment target triggers of a project, which deploy to a target when an event about that target is raised.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose deployment target triggers are read. These triggers are attached to a project, so this is required.",
				Required:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema("deployment target trigger", false),
			"take":     GetQueryTakeDatasourceSchema(),
			"project_deployment_target_triggers": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the deployment target triggers of the project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"description": GetReadonlyDescriptionDatasourceSchema("deployment target trigger"),
						"space_id":    GetSpaceIdDatasourceSchema("deployment target trigger", true),
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the trigger is attached to.",
							Computed:    true,
						},
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "Indicates that the trigger is disabled and will not run.",
							Computed:    true,
						},
						"should_redeploy": datasourceSchema.BoolAttribute{
							Description: "Indicates that the trigger deploys to a target even when it is already up to date with the current deployment.",
							Computed:    true,
						},
						"event_groups": datasourceSchema.ListAttribute{
							Description: "The event groups that restrict which targets raise an event the trigger reacts to.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"event_categories": datasourceSchema.ListAttribute{
							Description: "The event categories that restrict which targets raise an event the trigger reacts to.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"roles": datasourceSchema.ListAttribute{
							Description: "The roles that restrict which targets raise an event the trigger reacts to.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"environment_ids": datasourceSchema.ListAttribute{
							Description: "The environments that restrict which targets raise an event the trigger reacts to.",
							ElementType: types.StringType,
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// ProjectDeploymentTargetTriggerObjectType is the attribute type of a single
// element of the project_deployment_target_triggers list.
func ProjectDeploymentTargetTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":               types.StringType,
		"name":             types.StringType,
		"description":      types.StringType,
		"space_id":         types.StringType,
		"project_id":       types.StringType,
		"is_disabled":      types.BoolType,
		"should_redeploy":  types.BoolType,
		"event_groups":     types.ListType{ElemType: types.StringType},
		"event_categories": types.ListType{ElemType: types.StringType},
		"roles":            types.ListType{ElemType: types.StringType},
		"environment_ids":  types.ListType{ElemType: types.StringType},
	}
}
