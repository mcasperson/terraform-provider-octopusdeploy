package octopusdeploy

import (
	"context"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"log"
)

func resourceSSHConnectionDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceSSHConnectionDeploymentTargetCreate,
		CustomizeDiff: planTenantScope,
		DeleteContext: resourceSSHConnectionDeploymentTargetDelete,
		Description:   "This resource manages SSH connection deployment targets in Octopus Deploy. What the configuration leaves out of `is_disabled`, `machine_policy_id`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stays as it is in Octopus. Every other attribute that is left out is cleared by the next update. Import takes the ID of the target (`Machines-123`).",
		Importer:      getImporter(),
		ReadContext:   resourceSSHConnectionDeploymentTargetRead,
		Schema:        getSSHConnectionDeploymentTargetResourceSchema(),
		UpdateContext: resourceSSHConnectionDeploymentTargetUpdate,
	}
}

func resourceSSHConnectionDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandSSHConnectionDeploymentTarget(d)

	if err := checkConfiguredTenantedMode(d.GetRawConfig(), deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating SSH connection deployment target: %#v", deploymentTarget)

	client := m.(*client.Client)
	createdDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Add(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setSSHConnectionDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] SSH connection deployment target created (%s)", d.Id())
	return nil
}

func resourceSSHConnectionDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting SSH connection deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "SSH connection deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] SSH connection deployment target deleted")
	return nil
}

func resourceSSHConnectionDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading SSH connection deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "SSH connection deployment target")
	}

	if err := setSSHConnectionDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] SSH connection deployment target read (%s)", d.Id())
	return nil
}

func resourceSSHConnectionDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating SSH connection deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandSSHConnectionDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedTargetValues(d.GetRawConfig(), deploymentTarget, current)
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
	if err := setSSHConnectionDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] SSH connection deployment target updated (%s)", d.Id())
	return nil
}
