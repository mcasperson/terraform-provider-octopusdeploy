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

func resourceCloudRegionDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCloudRegionDeploymentTargetCreate,
		CustomizeDiff: planTenantScope,
		DeleteContext: resourceCloudRegionDeploymentTargetDelete,
		Description: "This resource manages cloud region deployment targets in Octopus Deploy. A cloud region stands for a region rather than a machine, so nothing is installed on it and nothing connects to it. A target name must be unique in the space.\n" +
			"\n" +
			"Steps for the target run on a worker of `default_worker_pool_id`, unless the step names a worker pool other than the default one. Without a worker pool they run on the default worker pool of the space, which is the Octopus Server itself when that pool has no workers.\n" +
			"\n" +
			"Octopus does not check the health of a cloud region: `health_status` is `Healthy` as long as the target is enabled. Package steps skip the target, and it does not count towards the number of targets in the license.\n" +
			"\n" +
			"What the configuration leaves out stays as it is in Octopus, except `default_worker_pool_id`, which is removed.\n" +
			"\n" +
			"Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importCloudRegionDeploymentTarget},
		ReadContext:   resourceCloudRegionDeploymentTargetRead,
		Schema:        getCloudRegionDeploymentTargetResourceSchema(),
		UpdateContext: resourceCloudRegionDeploymentTargetUpdate,
	}
}

func resourceCloudRegionDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandCloudRegionDeploymentTarget(d)

	log.Printf("[INFO] creating cloud region deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	warnings, err := checkCloudRegionDeploymentTarget(client, d, deploymentTarget)
	if err != nil {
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

	if err := setCloudRegionDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] cloud region deployment target created (%s)", d.Id())
	return warnings
}

func resourceCloudRegionDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting cloud region deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "cloud region deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] cloud region deployment target deleted")
	return nil
}

func resourceCloudRegionDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading cloud region deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "cloud region deployment target")
	}

	if err := setCloudRegionDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] cloud region deployment target read (%s)", d.Id())
	return nil
}

func resourceCloudRegionDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating cloud region deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandCloudRegionDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := keepUnnamedCloudRegionValues(d, deploymentTarget, current); err != nil {
		return diag.FromErr(err)
	}

	warnings, err := checkCloudRegionDeploymentTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	updatedDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Update(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	warnings = append(warnings, warnAboutRemovedWorkerPool(deploymentTarget, current)...)

	d.Partial(false)
	if err := setCloudRegionDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] cloud region deployment target updated (%s)", d.Id())
	return warnings
}
