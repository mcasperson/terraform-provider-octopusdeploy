package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureWebAppDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	endpoint := machines.NewAzureWebAppEndpoint()

	if v, ok := d.GetOk("account_id"); ok {
		endpoint.AccountID = v.(string)
	}

	if v, ok := d.GetOk("resource_group_name"); ok {
		endpoint.ResourceGroupName = v.(string)
	}

	if v, ok := d.GetOk("web_app_name"); ok {
		endpoint.WebAppName = v.(string)
	}

	if v, ok := d.GetOk("web_app_slot_name"); ok {
		endpoint.WebAppSlotName = v.(string)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenAzureWebAppDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource, _ := machines.ToEndpointResource(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["account_id"] = endpointResource.AccountID
	flattenedDeploymentTarget["resource_group_name"] = endpointResource.ResourceGroupName
	flattenedDeploymentTarget["web_app_name"] = endpointResource.WebAppName
	flattenedDeploymentTarget["web_app_slot_name"] = endpointResource.WebAppSlotName
	return flattenedDeploymentTarget
}

func getAzureWebAppDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getAzureWebAppDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["azure_web_app_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of Azure web app deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getAzureWebAppDeploymentTargetSchema() map[string]*schema.Schema {
	azureWebAppDeploymentTargetSchema := getDeploymentTargetSchema()

	azureWebAppDeploymentTargetSchema["endpoint"] = &schema.Schema{
		Computed:    true,
		Description: "The endpoint as Octopus reports it. This resource reads and writes the endpoint through the flat attributes above - `account_id`, `resource_group_name`, `web_app_name` and `web_app_slot_name` - and ignores anything written here: `communication_style = \"AzureWebApp\"` is accepted while planning, but the values in the block are never sent to Octopus, so the block shows in every later plan. Set the flat attributes instead. An Azure web app endpoint also carries a default worker pool, which this resource does not expose: a target that has one imported by an API client keeps it while its plan is empty, but any update through this provider clears it.",
		Elem:        &schema.Resource{Schema: getEndpointSchema()},
		MinItems:    1,
		Optional:    true,
		Type:        schema.TypeList,
	}

	azureWebAppDeploymentTargetSchema["account_id"] = &schema.Schema{
		Description: "The ID of the Azure account used to connect to the web app. Only an Azure service principal account or an Azure OpenID Connect account can back this target - any other type is refused with `The account type '…' isn't supported for this endpoint. Supported account types are: 'AzureServicePrincipal', 'AzureOidc'`. An ID that Octopus does not hold is refused with `Resource is not found or it doesn't exist in the current space context.`, and an empty value with `'Account' must not be empty.` Octopus does not contact Azure while the target is saved, and switching between the two account types updates the target in place.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["resource_group_name"] = &schema.Schema{
		Description: "The Azure resource group holding the web app. Octopus requires it (`'Resource Group' must not be empty.`) and trims it as it saves it, so a padded value is stored without its spaces and never reaches an empty plan. Nothing checks that the group exists - a wrong name only fails when a step runs. A step gets this as `Octopus.Action.Azure.ResourceGroupName`.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["web_app_name"] = &schema.Schema{
		Description: "The name of the Azure web app. Octopus requires it (`'Web App' must not be empty.`) and trims it as it saves it, so a padded value is stored without its spaces and never reaches an empty plan. Nothing checks that the web app exists - a wrong name only fails when a step runs. A step gets this as `Octopus.Action.Azure.WebAppName`, and it is also how Octopus labels the target.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["web_app_slot_name"] = &schema.Schema{
		Description: "The deployment slot of the web app, for example `staging`; omit it to deploy to the production slot. Octopus trims it as it saves it, so a padded value never reaches an empty plan. Unlike the Computed attributes of this resource, removing it from the configuration or setting it to `\"\"` clears the stored slot. A step gets it as `Octopus.Action.Azure.WebAppSlot`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	return azureWebAppDeploymentTargetSchema
}

func setAzureWebAppDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.AzureWebAppEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"account_id":          endpointResource.AccountID,
		"resource_group_name": endpointResource.ResourceGroupName,
		"web_app_name":        endpointResource.WebAppName,
		"web_app_slot_name":   endpointResource.WebAppSlotName,
	}); err != nil {
		return err
	}

	return setDeploymentTarget(ctx, d, deploymentTarget)
}
