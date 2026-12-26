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
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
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
		Description: "The ID of the worker pool that steps for this target run on. When this is left out or empty, the target has no worker pool, and steps run on the default worker pool of the space, which is the Octopus Server itself when that pool has no workers. A step that names a worker pool other than the default one ignores this value. Octopus does not check that the pool exists, and a step that needs a missing pool fails, so the provider gives a warning when it does not find the pool in the space of the target.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	return cloudRegionDeploymentTargetSchema
}

// getCloudRegionDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getCloudRegionDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getCloudRegionDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["default_worker_pool_id"].DiffSuppressFunc = suppressCaseDifference
	attributes["default_worker_pool_id"].ValidateDiagFunc = validateTargetWorkerPoolID
	return attributes
}

func setCloudRegionDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.CloudRegionEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := d.Set("default_worker_pool_id", endpointResource.DefaultWorkerPoolID); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
