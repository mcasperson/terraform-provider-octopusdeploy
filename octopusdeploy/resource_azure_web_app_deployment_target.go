package octopusdeploy

import (
	"context"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceAzureWebAppDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureWebAppDeploymentTargetCreate,
		CustomizeDiff: planAzureWebAppDeploymentTarget,
		DeleteContext: resourceAzureWebAppDeploymentTargetDelete,
		Description: "This resource manages Azure web app deployment targets in Octopus Deploy. A target name must be unique in the space.\n" +
			"\n" +
			"Octopus does not contact Azure when it saves the target. A health check reports a wrong name or account later, in `health_status` and `status_summary`.\n" +
			"\n" +
			"What the configuration leaves out stays as it is in Octopus, except `web_app_slot_name`: without it, deployments go to the production slot of the web app.\n" +
			"\n" +
			"Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importAzureWebAppDeploymentTarget},
		ReadContext:   resourceAzureWebAppDeploymentTargetRead,
		Schema:        getAzureWebAppDeploymentTargetResourceSchema(),
		UpdateContext: resourceAzureWebAppDeploymentTargetUpdate,
	}
}

func importAzureWebAppDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}

func resourceAzureWebAppDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAzureWebAppDeploymentTarget(d)

	log.Printf("[INFO] creating Azure web app deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	warnings, err := checkAzureWebAppDeploymentTarget(client, d, deploymentTarget)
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

	if err := setAzureWebAppDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure web app deployment target created (%s)", d.Id())
	return warnings
}

func resourceAzureWebAppDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure web app deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "Azure web app deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] Azure web app deployment target deleted")
	return nil
}

func resourceAzureWebAppDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure web app deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Azure web app deployment target")
	}

	if err := setAzureWebAppDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure web app deployment target read (%s)", d.Id())
	return nil
}

func resourceAzureWebAppDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Azure web app deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandAzureWebAppDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if _, err := internal.AsEndpoint[*machines.AzureWebAppEndpoint](current.GetID(), current.Endpoint); err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedWebAppValues(d, deploymentTarget, current)

	warnings, err := checkAzureWebAppDeploymentTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	updatedDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Update(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	warnings = append(warnings, warnAboutRemovedSlot(deploymentTarget, current)...)

	d.Partial(false)
	if err := setAzureWebAppDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure web app deployment target updated (%s)", d.Id())
	return warnings
}
