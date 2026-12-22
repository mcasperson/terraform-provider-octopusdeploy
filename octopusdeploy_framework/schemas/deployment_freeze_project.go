package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type DeploymentFreezeProjectSchema struct{}

type DeploymentFreezeProjectResourceModel struct {
	DeploymentFreezeID types.String `tfsdk:"deploymentfreeze_id"`
	ProjectID          types.String `tfsdk:"project_id"`
	EnvironmentIDs     types.List   `tfsdk:"environment_ids"`
	ResourceModel
}

func (d DeploymentFreezeProjectSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Adds one project scope to an existing deployment freeze: the freeze, the project it freezes and the environments to " +
			"freeze on that project. Octopus keeps project scopes inside the freeze document as a map of project id to environment ids, so " +
			"this resource writes one entry of that map rather than a record of its own; its id is the freeze id and the project id joined " +
			"with a colon (e.g. 'DeploymentFreezes-1:Projects-2'). A freeze can hold one scope entry per project, and adding or removing an " +
			"entry here leaves the freeze itself and its other entries alone. Import is not supported. " +
			"Requires Octopus Server 2025.1 or later.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"deploymentfreeze_id": resourceSchema.StringAttribute{
				Description: "The deployment freeze this scope is added to, e.g. 'DeploymentFreezes-1'. The scope lives inside that freeze, so " +
					"naming a different freeze here moves the scope to it, which replaces the resource.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The project this scope freezes, e.g. 'Projects-2'. One scope entry covers one project; use one resource per " +
					"project, because two entries naming the same freeze and project write and delete the same map entry and overwrite each " +
					"other. Octopus checks that the project exists but the check crosses spaces, so a project from another space is accepted " +
					"with no warning. Changing this id replaces the scope.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"environment_ids": resourceSchema.ListAttribute{
				Description: "The environments frozen on this project. At least one is required: an empty list is refused while planning, and " +
					"omitting the attribute reaches Octopus, which refuses it with 'ProjectEnvironmentScope must contain the id of at least " +
					"one environment for each project to freeze'. Only an entirely unscoped freeze covers every environment. Octopus checks " +
					"that each id exists - an unknown one is refused with 'One or more referenced environments do not exist: ...' - but never " +
					"that the project deploys to it, and the check crosses spaces, so an environment from another space is accepted. The ids " +
					"come back in the order they are written.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
			},
		},
	}
}

func (d DeploymentFreezeProjectSchema) GetDatasourceSchema() datasourceSchema.Schema {
	//TODO implement me
	panic("implement me")
}

var _ EntitySchema = DeploymentFreezeProjectSchema{}
