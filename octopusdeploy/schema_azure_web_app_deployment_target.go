package octopusdeploy

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureWebAppDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	text := func(name string) string { return strings.TrimSpace(d.Get(name).(string)) }

	endpoint := machines.NewAzureWebAppEndpoint()
	endpoint.AccountID = text("account_id")
	endpoint.DefaultWorkerPoolID = text("default_worker_pool_id")
	endpoint.ResourceGroupName = text("resource_group_name")
	endpoint.WebAppName = text("web_app_name")
	endpoint.WebAppSlotName = text("web_app_slot_name")

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenAzureWebAppDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["account_id"] = endpointResource.AccountID
	flattenedDeploymentTarget["default_worker_pool_id"] = azureWebAppWorkerPoolID(deploymentTarget)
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

	azureWebAppDeploymentTargetSchema["account_id"] = &schema.Schema{
		Description: "The ID of the Azure service principal or Azure OpenID Connect account that connects to the web app. Octopus refuses any other type of account, and an account that is not available in all `environments` of the target. The name of an account does not work.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["default_worker_pool_id"] = &schema.Schema{
		Computed:    true,
		Description: "The ID of the worker pool that health checks and steps for this target run on. When this is left out, the pool that Octopus holds stays. Use `\"\"` to remove it. Octopus does not check that the pool exists, so the provider warns when it does not find it.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["resource_group_name"] = &schema.Schema{
		Description: "The Azure resource group of the web app. Octopus does not check that it exists, so a wrong name only fails in a health check or a deployment.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["web_app_name"] = &schema.Schema{
		Description: "The name of the Azure web app, without a slot. Steps also read `app/slot` and `app(slot)` as a slot, but health checks do not. Such a name is refused together with `web_app_slot_name`, because steps then ignore `web_app_slot_name`, and `app/` deploys to production. Octopus does not check that the web app exists.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureWebAppDeploymentTargetSchema["web_app_slot_name"] = &schema.Schema{
		Description: "The deployment slot of the web app, for example `staging`. **Without it, deployments go to the web app itself, which is its production slot**, so the provider warns when an update removes the slot. Do not use `production` for that, because Octopus looks for a slot with this name. The `Deploy an Azure App Service` step creates a slot that does not exist when it deploys a package, so check the spelling.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	return azureWebAppDeploymentTargetSchema
}

// getAzureWebAppDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getAzureWebAppDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getAzureWebAppDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["account_id"].DiffSuppressFunc = suppressSameOption
	attributes["account_id"].ValidateDiagFunc = refuseBlankText
	attributes["default_worker_pool_id"].DiffSuppressFunc = suppressCaseDifference
	attributes["resource_group_name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["resource_group_name"].ValidateDiagFunc = validateAll(refuseBlankText, refuseDateText, warnAboutAzureName("_.()"))
	attributes["web_app_name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["web_app_name"].ValidateDiagFunc = validateAll(refuseBlankText, refuseDateText, warnAboutAzureName(""))
	attributes["web_app_slot_name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["web_app_slot_name"].ValidateDiagFunc = validateSlotName
	return attributes
}

// azureWebAppWorkerPoolID reads the pool from the endpoint, because the client library
// leaves it out of the EndpointResource of an Azure web app.
func azureWebAppWorkerPoolID(deploymentTarget *machines.DeploymentTarget) string {
	if endpoint, ok := deploymentTarget.Endpoint.(*machines.AzureWebAppEndpoint); ok && endpoint != nil {
		return endpoint.DefaultWorkerPoolID
	}
	return ""
}

func setAzureWebAppDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.AzureWebAppEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"account_id":             usableAccountID(endpointResource.AccountID),
		"default_worker_pool_id": azureWebAppWorkerPoolID(deploymentTarget),
		"resource_group_name":    endpointResource.ResourceGroupName,
		"web_app_name":           endpointResource.WebAppName,
		"web_app_slot_name":      endpointResource.WebAppSlotName,
	}); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
