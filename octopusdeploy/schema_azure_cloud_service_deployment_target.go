package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureCloudServiceDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	endpoint := machines.NewAzureCloudServiceEndpoint()

	if v, ok := d.GetOk("account_id"); ok {
		endpoint.AccountID = v.(string)
	}

	if v, ok := d.GetOk("cloud_service_name"); ok {
		endpoint.CloudServiceName = v.(string)
	}

	if v, ok := d.GetOk("default_worker_pool_id"); ok {
		endpoint.DefaultWorkerPoolID = v.(string)
	}

	if v, ok := d.GetOk("slot"); ok {
		endpoint.Slot = v.(string)
	}

	if v, ok := d.GetOk("storage_account_name"); ok {
		endpoint.StorageAccountName = v.(string)
	}

	if v, ok := d.GetOk("swap_if_possible"); ok {
		endpoint.SwapIfPossible = v.(bool)
	}

	if v, ok := d.GetOk("use_current_instance_count"); ok {
		endpoint.UseCurrentInstanceCount = v.(bool)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenAzureCloudServiceDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["account_id"] = endpointResource.AccountID
	flattenedDeploymentTarget["cloud_service_name"] = endpointResource.CloudServiceName
	flattenedDeploymentTarget["default_worker_pool_id"] = endpointResource.DefaultWorkerPoolID
	flattenedDeploymentTarget["slot"] = endpointResource.Slot
	flattenedDeploymentTarget["storage_account_name"] = endpointResource.StorageAccountName
	flattenedDeploymentTarget["swap_if_possible"] = endpointResource.SwapIfPossible
	flattenedDeploymentTarget["use_current_instance_count"] = endpointResource.UseCurrentInstanceCount
	return flattenedDeploymentTarget
}

func getAzureCloudServiceDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getAzureCloudServiceDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["azure_cloud_service_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of Azure cloud service deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getAzureCloudServiceDeploymentTargetSchema() map[string]*schema.Schema {
	azureCloudServiceDeploymentTargetSchema := getDeploymentTargetSchema()

	azureCloudServiceDeploymentTargetSchema["account_id"] = &schema.Schema{
		Description: "The ID of the Azure subscription account (`octopusdeploy_azure_subscription_account`) that Octopus uses to access the cloud service. No other type of account can be used.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureCloudServiceDeploymentTargetSchema["cloud_service_name"] = &schema.Schema{
		Description: "The name of the Azure cloud service this target deploys to.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureCloudServiceDeploymentTargetSchema["default_worker_pool_id"] = &schema.Schema{
		Description: "The ID of the worker pool that runs steps against this target. Octopus does not check that the pool exists, so the provider gives a warning when it does not find it. Removing the attribute clears the pool.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureCloudServiceDeploymentTargetSchema["slot"] = &schema.Schema{
		Description: "The deployment slot to deploy to, `Staging` or `Production`. Octopus stores any text.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureCloudServiceDeploymentTargetSchema["storage_account_name"] = &schema.Schema{
		Description: "The name of the Azure storage account that holds the cloud service deployment.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureCloudServiceDeploymentTargetSchema["swap_if_possible"] = &schema.Schema{
		Description: "Whether the deployment may be swapped between slots.",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	azureCloudServiceDeploymentTargetSchema["use_current_instance_count"] = &schema.Schema{
		Description: "Whether the instance count the deployment already has is retained.",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	return azureCloudServiceDeploymentTargetSchema
}

// getAzureCloudServiceDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getAzureCloudServiceDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getAzureCloudServiceDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["account_id"].ValidateDiagFunc = refuseBlankText
	for _, name := range []string{"cloud_service_name", "storage_account_name"} {
		attributes[name].DiffSuppressFunc = suppressSurroundingWhiteSpace
		attributes[name].ValidateDiagFunc = refuseBlankText
	}
	attributes["slot"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["default_worker_pool_id"].DiffSuppressFunc = suppressCaseDifference
	return attributes
}

func setAzureCloudServiceDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.AzureCloudServiceEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"account_id":                 endpointResource.AccountID,
		"cloud_service_name":         endpointResource.CloudServiceName,
		"default_worker_pool_id":     endpointResource.DefaultWorkerPoolID,
		"slot":                       endpointResource.Slot,
		"storage_account_name":       endpointResource.StorageAccountName,
		"swap_if_possible":           endpointResource.SwapIfPossible,
		"use_current_instance_count": endpointResource.UseCurrentInstanceCount,
	}); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
