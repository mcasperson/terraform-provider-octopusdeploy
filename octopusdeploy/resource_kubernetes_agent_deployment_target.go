package octopusdeploy

import (
	"context"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceKubernetesAgentDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceKubernetesAgentDeploymentTargetCreate,
		CustomizeDiff: planTenantScope,
		DeleteContext: resourceKubernetesAgentDeploymentTargetDelete,
		Description:   "This resource manages Kubernetes agent deployment targets in Octopus Deploy. A target name must be unique in the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.`. Two targets may share one polling URI; Octopus does not refuse it, and the agent that connects decides which of them the messages go to. What the configuration leaves out of `is_disabled`, `upgrade_locked`, `default_namespace`, `machine_policy_id`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stays as it is in Octopus. Every other attribute that is left out is cleared by the next update. Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importKubernetesAgentDeploymentTarget},
		ReadContext:   resourceKubernetesAgentDeploymentTargetRead,
		Schema:        getKubernetesAgentDeploymentTargetSchemaForResource(),
		UpdateContext: resourceKubernetesAgentDeploymentTargetUpdate,
	}
}

func importKubernetesAgentDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}

func resourceKubernetesAgentDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandKubernetesAgentDeploymentTarget(d)

	log.Printf("[INFO] creating Kubernetes agent deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	if err := checkConfiguredTenantedMode(d.GetRawConfig(), deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	createdDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Add(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setKubernetesAgentDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes agent deployment target created (%s)", d.Id())
	return nil
}

func resourceKubernetesAgentDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Kubernetes agent deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "kubernetes agent deployment target")
	}

	if err := setKubernetesAgentDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes agent deployment target read (%s)", d.Id())
	return nil
}

func resourceKubernetesAgentDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Kubernetes agent deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "kubernetes agent deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] Kubernetes agent deployment target deleted")
	return nil
}

func resourceKubernetesAgentDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Kubernetes agent deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandKubernetesAgentDeploymentTarget(d)
	deploymentTarget.ID = d.Id()
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedKubernetesAgentValues(d.GetRawConfig(), deploymentTarget, current)

	if err := checkConfiguredTenantedMode(d.GetRawConfig(), deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	updatedDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Update(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setKubernetesAgentDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes agent deployment target updated (%s)", d.Id())
	return nil
}
