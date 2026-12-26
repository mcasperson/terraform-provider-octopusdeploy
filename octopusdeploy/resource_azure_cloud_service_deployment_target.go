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

func resourceAzureCloudServiceDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureCloudServiceDeploymentTargetCreate,
		CustomizeDiff: planAzureCloudServiceDeploymentTarget,
		DeleteContext: resourceAzureCloudServiceDeploymentTargetDelete,
		Description: "This resource manages Azure cloud service deployment targets in Octopus Deploy.\n" +
			"\n" +
			"~> **Retired.** Microsoft has retired Azure Cloud Services, so do not use this resource for new targets. Octopus Deploy 2024.4.4851 and later refuses to create these targets, and the provider reports that while planning. " +
			"That includes every replacement, because the existing target would be deleted and could not be created again.\n" +
			"\n" +
			"Octopus Deploy 2026.2.4271 removed the type. The upgrade turns every existing target into a cloud region. The provider then gives a warning, and this resource can only delete the target. To keep the target, import it as " +
			"`octopusdeploy_cloud_region_deployment_target`, and take this resource out of the state with a `removed` block or with `terraform state rm`:\n" +
			"\n" +
			"```terraform\n" +
			"removed {\n" +
			"  from = octopusdeploy_azure_cloud_service_deployment_target.example\n" +
			"  lifecycle {\n" +
			"    destroy = false\n" +
			"  }\n" +
			"}\n" +
			"\n" +
			"import {\n" +
			"  to = octopusdeploy_cloud_region_deployment_target.example\n" +
			"  id = \"Machines-123\"\n" +
			"}\n" +
			"```\n" +
			"\n" +
			"Only removing the resource from the configuration deletes the target in Octopus. `azure_cloud_service_legacy_mode` of `octopusdeploy_deprecations_configuration` does not bring the type back.\n" +
			"\n" +
			"What the configuration leaves out of `is_disabled`, `machine_policy_id`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stays as it is in Octopus. Every other attribute that is left out is cleared by the next update. " +
			"Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importAzureCloudServiceDeploymentTarget},
		ReadContext:   resourceAzureCloudServiceDeploymentTargetRead,
		Schema:        getAzureCloudServiceDeploymentTargetResourceSchema(),
		UpdateContext: resourceAzureCloudServiceDeploymentTargetUpdate,
	}
}

func importAzureCloudServiceDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}

func resourceAzureCloudServiceDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAzureCloudServiceDeploymentTarget(d)

	log.Printf("[INFO] creating Azure cloud service deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	warnings, err := checkAzureCloudServiceDeploymentTarget(client, d, deploymentTarget)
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

	if err := setAzureCloudServiceDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure cloud service deployment target created (%s)", d.Id())
	return warnings
}

func resourceAzureCloudServiceDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure cloud service deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "Azure cloud service deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] Azure cloud service deployment target deleted")
	return nil
}

func resourceAzureCloudServiceDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure cloud service deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Azure cloud service deployment target")
	}

	if isConvertedCloudService(d, deploymentTarget) {
		// An error would block every plan, and the destroy as well. The attributes of the
		// cloud service stay in the state, because Octopus no longer holds them.
		if err := setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget); err != nil {
			return diag.FromErr(err)
		}
		return warnAboutConvertedCloudService(d.Id())
	}

	if err := setAzureCloudServiceDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		if isCloudRegion(deploymentTarget) {
			return diag.Errorf("%s. It is a cloud region, also when it was an Azure cloud service before the upgrade of Octopus: import it as octopusdeploy_cloud_region_deployment_target", err)
		}
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure cloud service deployment target read (%s)", d.Id())
	return nil
}

func resourceAzureCloudServiceDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Azure cloud service deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandAzureCloudServiceDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if isConvertedCloudService(d, current) {
		return diag.Errorf("%s cannot be updated: %s", d.Id(), describeConvertedCloudService(d.Id()))
	}
	keepUnnamedTargetValues(d.GetRawConfig(), deploymentTarget, current)

	warnings, err := checkAzureCloudServiceDeploymentTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	updatedDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Update(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setAzureCloudServiceDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure cloud service deployment target updated (%s)", d.Id())
	return warnings
}

// checkAzureCloudServiceDeploymentTarget repeats the checks of the plan with the values
// that are only known now, and warns about a worker pool that does not exist.
func checkAzureCloudServiceDeploymentTarget(client *client.Client, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) (diag.Diagnostics, error) {
	if err := checkConfiguredTenantedMode(d.GetRawConfig(), deploymentTarget); err != nil {
		return nil, err
	}

	endpoint := deploymentTarget.Endpoint.(*machines.AzureCloudServiceEndpoint)
	workerPoolID, warnings := resolveDefaultWorkerPool(client, deploymentTarget.SpaceID, endpoint.DefaultWorkerPoolID)
	endpoint.DefaultWorkerPoolID = workerPoolID
	return warnings, nil
}
