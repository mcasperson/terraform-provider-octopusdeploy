package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type DeploymentFreezeTenantSchema struct{}

type DeploymentFreezeTenantResourceModel struct {
	DeploymentFreezeID types.String `tfsdk:"deploymentfreeze_id"`
	TenantID           types.String `tfsdk:"tenant_id"`
	ProjectID          types.String `tfsdk:"project_id"`
	EnvironmentID      types.String `tfsdk:"environment_id"`
	ResourceModel
}

var tenantIDFormat = regexp.MustCompile(`^(?i:tenants)-[0-9]+$`)

func (d DeploymentFreezeTenantSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Adds a tenant to a deployment freeze, so that the freeze blocks deployments of one project to one environment for this tenant. " +
			"It does not block other tenants, deployments without a tenant, or runbook runs. " +
			"The tenant must be connected to the project in the environment, for example with `octopusdeploy_tenant_project`. Use one resource for each combination. " +
			"The ID is `<deployment-freeze-id>:<tenant-id>:<project-id>:<environment-id>`. Requires Octopus Server 2025.1 or later.\n\n" +
			"Octopus still creates a deployment for a frozen tenant, and its task then fails. On a server where the feature toggle `deployment-freeze-precondition` is off, " +
			"the deployment can succeed although the freeze is active, and the plan shows a warning. " +
			"`octopusdeploy_deployment_freeze_project` does not have this problem, but freezes all tenants.\n\n" +
			"When a tenant in a freeze is disconnected from the project or the environment, Octopus refuses every change to the freeze until the tenant is connected again " +
			"or the scope is removed. Take `tenant_id` from the `octopusdeploy_tenant_project`, so that Terraform connects the tenant first and removes the scope first.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": resourceSchema.StringAttribute{
				Description: "The IDs of the deployment freeze, tenant, project and environment, such as `DeploymentFreezes-1:Tenants-2:Projects-3:Environments-4`.",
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
			"tenant_id": resourceSchema.StringAttribute{
				Description: "The ID of the tenant to freeze, such as `Tenants-2`. When this, `project_id` or `environment_id` changes, the scope moves in one request, " +
					"and Octopus keeps the old scope if it refuses the new one.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(tenantIDFormat, "must be the ID of a tenant, such as Tenants-1. Use the id of an octopusdeploy_tenant"),
				},
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The ID of the project that is frozen for the tenant, such as `Projects-3`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(projectIDFormat, "must be the ID of a project, such as Projects-1. Use the id of an octopusdeploy_project"),
				},
			},
			"environment_id": resourceSchema.StringAttribute{
				Description: "The ID of the environment in which the project is frozen for the tenant, such as `Environments-4`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(environmentIDFormat, "must be the ID of an environment, such as Environments-1. Use the id of an octopusdeploy_environment"),
				},
			},
		},
	}
}

func (d DeploymentFreezeTenantSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about deployment freeze tenant scopes",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"deploymentfreeze_id": datasourceSchema.StringAttribute{
				Description: "The deployment freeze ID associated with this freeze scope",
				Required:    true,
			},
			"tenant_id": datasourceSchema.StringAttribute{
				Description: "The tenant ID associated with this freeze scope",
				Required:    true,
			},
			"project_id": datasourceSchema.StringAttribute{
				Description: "The project ID associated with this freeze scope",
				Required:    true,
			},
			"environment_id": datasourceSchema.StringAttribute{
				Description: "The environment ID associated with this freeze scope",
				Required:    true,
			},
		},
	}
}

var _ EntitySchema = DeploymentFreezeTenantSchema{}
