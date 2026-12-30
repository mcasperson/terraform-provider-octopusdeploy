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

func resourceOfflinePackageDropDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceOfflinePackageDropDeploymentTargetCreate,
		CustomizeDiff: planOfflinePackageDropDeploymentTarget,
		DeleteContext: resourceOfflinePackageDropDeploymentTargetDelete,
		Description: "This resource manages offline package drop deployment targets in Octopus Deploy. An offline package drop target is a folder: Octopus drops the packages of a release into it instead of deploying to a machine.\n" +
			"\n" +
			"Octopus does not health check the target: `health_status` is `Healthy` as long as it is enabled. The target counts towards the number of targets in the license.\n" +
			"\n" +
			"`sensitive_variables_encryption_password` encrypts the sensitive variables of the drop and is write-only: Octopus never returns it. A create must name it. On an update, leaving it out keeps the password Octopus holds, and naming a new one changes it; Octopus refuses to remove a password.\n" +
			"\n" +
			"The `destination` block names where the packages go. A write replaces it, so a target that leaves the block out keeps the destination Octopus holds, and a new one gets the `Artifact` default.\n" +
			"\n" +
			"What the configuration leaves out stays as it is in Octopus.\n" +
			"\n" +
			"Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importOfflinePackageDropDeploymentTarget},
		ReadContext:   resourceOfflinePackageDropDeploymentTargetRead,
		Schema:        getOfflinePackageDropDeploymentTargetResourceSchema(),
		UpdateContext: resourceOfflinePackageDropDeploymentTargetUpdate,
	}
}

func resourceOfflinePackageDropDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandOfflinePackageDropDeploymentTarget(d)

	log.Printf("[INFO] creating offline package drop deployment target: %s", deploymentTarget.Name)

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

	if err := setOfflinePackageDropDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] offline package drop deployment target created (%s)", d.Id())
	return nil
}

func resourceOfflinePackageDropDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting offline package drop deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "offline package drop deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] offline package drop deployment target deleted")
	return nil
}

func resourceOfflinePackageDropDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading offline package drop deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "offline package drop deployment target")
	}

	if err := setOfflinePackageDropDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] offline package drop deployment target read (%s)", d.Id())
	return nil
}

func resourceOfflinePackageDropDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating offline package drop deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandOfflinePackageDropDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	password, _ := d.Get("sensitive_variables_encryption_password").(string)
	if err := keepUnnamedOfflinePackageDropValues(d.GetRawConfig(), password, deploymentTarget, current); err != nil {
		return diag.FromErr(err)
	}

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
	if err := setOfflinePackageDropDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] offline package drop deployment target updated (%s)", d.Id())
	return nil
}

func importOfflinePackageDropDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}
