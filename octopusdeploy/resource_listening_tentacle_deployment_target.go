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

func resourceListeningTentacleDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceListeningTentacleDeploymentTargetCreate,
		CustomizeDiff: planTenantScope,
		DeleteContext: resourceListeningTentacleDeploymentTargetDelete,
		Description:   "This resource manages listening tentacle deployment targets in Octopus Deploy. A target name must be unique in the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.`. What the configuration leaves out of `is_disabled`, `machine_policy_id`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stays as it is in Octopus. Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importListeningTentacleDeploymentTarget},
		ReadContext:   resourceListeningTentacleDeploymentTargetRead,
		Schema:        getListeningTentacleDeploymentTargetResourceSchema(),
		UpdateContext: resourceListeningTentacleDeploymentTargetUpdate,
	}
}

func importListeningTentacleDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}

func resourceListeningTentacleDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandListeningTentacleDeploymentTarget(d)

	log.Printf("[INFO] creating listening tentacle deployment target: %s", deploymentTarget.Name)

	if err := checkConfiguredTenantedMode(d.GetRawConfig(), deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	client := m.(*client.Client)
	createdDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Add(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setListeningTentacleDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] listening tentacle deployment target created (%s)", d.Id())
	return nil
}

func resourceListeningTentacleDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting listening tentacle deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "listening tentacle deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] listening tentacle deployment target deleted")
	return nil
}

func resourceListeningTentacleDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading listening tentacle deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "listening tentacle deployment target")
	}

	if err := setListeningTentacleDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] listening tentacle deployment target read (%s)", d.Id())
	return nil
}

func resourceListeningTentacleDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating listening tentacle deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandListeningTentacleDeploymentTarget(d)
	client := m.(*client.Client)

	// A write replaces the whole target, so take what the configuration leaves out from
	// what Octopus holds now: a target that was disabled or limited to tenants since the
	// plan would otherwise be opened again.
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
	if err := setListeningTentacleDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] listening tentacle deployment target updated (%s)", d.Id())
	return nil
}
