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

func resourceAwsEcsClusterDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAwsEcsClusterDeploymentTargetCreate,
		CustomizeDiff: planAwsEcsClusterDeploymentTarget,
		DeleteContext: resourceAwsEcsClusterDeploymentTargetDelete,
		Description:   "This resource manages Amazon ECS cluster deployment targets in Octopus Deploy. A target name must be unique in the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.`. What the configuration leaves out of `is_disabled`, `machine_policy_id`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stays as it is in Octopus. Every other attribute that is left out is cleared by the next update. Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importAwsEcsClusterDeploymentTarget},
		ReadContext:   resourceAwsEcsClusterDeploymentTargetRead,
		Schema:        getAwsEcsClusterDeploymentTargetResourceSchema(),
		UpdateContext: resourceAwsEcsClusterDeploymentTargetUpdate,
	}
}

func importAwsEcsClusterDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}

func resourceAwsEcsClusterDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAwsEcsClusterDeploymentTarget(d)

	log.Printf("[INFO] creating Amazon ECS cluster deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	warnings, err := checkAwsEcsClusterDeploymentTarget(client, d, deploymentTarget)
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

	if err := setAwsEcsClusterDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target created (%s)", d.Id())
	return warnings
}

func resourceAwsEcsClusterDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Amazon ECS cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "Amazon ECS cluster deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] Amazon ECS cluster deployment target deleted")
	return nil
}

func resourceAwsEcsClusterDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Amazon ECS cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Amazon ECS cluster deployment target")
	}

	if err := setAwsEcsClusterDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target read (%s)", d.Id())
	return nil
}

func resourceAwsEcsClusterDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Amazon ECS cluster deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandAwsEcsClusterDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedTargetValues(d.GetRawConfig(), deploymentTarget, current)

	warnings, err := checkAwsEcsClusterDeploymentTarget(client, d, deploymentTarget)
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
	if err := setAwsEcsClusterDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target updated (%s)", d.Id())
	return warnings
}

// checkAwsEcsClusterDeploymentTarget repeats the checks of the plan with the values that
// are only known now, and returns what works but is probably not meant.
func checkAwsEcsClusterDeploymentTarget(client *client.Client, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) (diag.Diagnostics, error) {
	anyMembers := len(deploymentTarget.TenantIDs)+len(deploymentTarget.TenantTags) > 0
	if mode := configuredValue(d.GetRawConfig(), "tenanted_deployment_participation"); !mode.IsNull() {
		if err := checkTenantedMode(string(deploymentTarget.TenantedDeploymentMode), anyMembers, true); err != nil {
			return nil, err
		}
	}

	endpoint := deploymentTarget.Endpoint.(*machines.AwsEcsClusterEndpoint)
	workerPoolID, warnings := resolveDefaultWorkerPool(client, deploymentTarget.SpaceID, endpoint.DefaultWorkerPoolID)
	endpoint.DefaultWorkerPoolID = workerPoolID
	return append(warnings, warnAboutUnusedAwsCredentials(endpoint)...), nil
}
