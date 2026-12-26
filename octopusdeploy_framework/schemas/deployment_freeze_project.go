package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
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

var (
	deploymentFreezeIDFormat = regexp.MustCompile(`^(?i:deploymentfreezes)-[0-9]+$`)
	projectIDFormat          = regexp.MustCompile(`^(?i:projects)-[0-9]+$`)
	environmentIDFormat      = regexp.MustCompile(`^(?i:environments)-[0-9]+$`)
)

func (d DeploymentFreezeProjectSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Adds a project to a deployment freeze, so that the freeze blocks deployments of the project to the environments listed here. " +
			"It blocks deployments with and without a tenant, but not runbook runs. " +
			"A freeze has one scope for each project, so use one resource for each freeze and project. The scopes of other projects are not changed. " +
			"The ID is `<deployment-freeze-id>:<project-id>`. Requires Octopus Server 2025.1 or later.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": resourceSchema.StringAttribute{
				Description: "The ID of the deployment freeze and of the project, such as `DeploymentFreezes-1:Projects-2`.",
				Computed:    true,
			},
			"deploymentfreeze_id": resourceSchema.StringAttribute{
				Description: "The ID of the deployment freeze, such as `DeploymentFreezes-1`. Changing it replaces the scope.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(deploymentFreezeIDFormat, "must be the ID of a deployment freeze, such as DeploymentFreezes-1"),
				},
				PlanModifiers: []planmodifier.String{
					replaceUnlessEqualFold("Replaces the scope when the deployment freeze changes."),
				},
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The ID of the project to freeze, such as `Projects-2`. When it changes, the scope moves to the new project in one request, " +
					"and Octopus keeps the old scope if it refuses the new one.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(projectIDFormat, "must be the ID of a project, such as Projects-1. Use the id of an octopusdeploy_project"),
				},
			},
			"environment_ids": resourceSchema.ListAttribute{
				Description: "The IDs of the environments in which the project is frozen, such as `Environments-1`. At least one is required. " +
					"The project can still be deployed to all other environments. Name environments of the space the project is in: Octopus also accepts those of " +
					"another space, but they block nothing. The order has no meaning.",
				ElementType: types.StringType,
				Required:    true,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					noNullListElementsValidator{},
					listvalidator.ValueStringsAre(stringvalidator.RegexMatches(environmentIDFormat, "must be the ID of an environment, such as Environments-1. Use the id of an octopusdeploy_environment")),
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
