package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandCloudRegionDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	endpoint := machines.NewCloudRegionEndpoint()

	if v, ok := d.GetOk("default_worker_pool_id"); ok {
		endpoint.DefaultWorkerPoolID = v.(string)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenCloudRegionDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource, _ := machines.ToEndpointResource(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["default_worker_pool_id"] = endpointResource.DefaultWorkerPoolID
	return flattenedDeploymentTarget
}

func getCloudRegionDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getCloudRegionDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["cloud_region_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of cloud region deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getCloudRegionDeploymentTargetSchema() map[string]*schema.Schema {
	cloudRegionDeploymentTargetSchema := getDeploymentTargetSchema()

	cloudRegionDeploymentTargetSchema["default_worker_pool_id"] = &schema.Schema{
		Description: "The ID of the worker pool that steps running against this deployment target are executed on. Octopus does not check that the pool exists - an id naming no pool is stored as given - and unlike `machine_policy_id` it is not kept across a write that names none, so removing this attribute clears the pool. A cloud region target runs its steps on a worker, so this is the only endpoint setting the resource carries.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	return cloudRegionDeploymentTargetSchema
}

func setCloudRegionDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.CloudRegionEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := d.Set("default_worker_pool_id", endpointResource.DefaultWorkerPoolID); err != nil {
		return err
	}

	return setDeploymentTarget(ctx, d, deploymentTarget)
}
