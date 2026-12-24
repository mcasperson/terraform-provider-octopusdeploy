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
		DeleteContext: resourceAzureCloudServiceDeploymentTargetDelete,
		Description: "This resource manages Azure cloud service deployment targets in Octopus Deploy.\n" +
			"\n" +
			"Octopus Deploy has retired Azure cloud service deployment targets. A current server no longer registers " +
			"the `AzureCloudService` endpoint type and refuses the create outright; measured on 2027.1.1061, which " +
			"answers ``Unable to determine type to deserialize. CommunicationStyle `AzureCloudService` does not map " +
			"to a known type. Valid values: AwsEcsCluster, Kubernetes, AzureServiceFabricCluster, AzureWebApp, None, " +
			"KubernetesTentacle, TentaclePassive, OfflineDrop, TentacleActive, Ssh, StepPackage``. Nothing re-enables " +
			"the type: the `azure_cloud_service_legacy_mode` field of `octopusdeploy_deprecations_configuration` is " +
			"absent where the deprecations configuration feature is off (the API answers 404) and no server code reads " +
			"it when building the endpoint registry, so this resource works only against a server that still supports " +
			"the type. The Azure target types a current server accepts are `AzureWebApp`, " +
			"`AzureServiceFabricCluster` and `AwsEcsCluster`.",
		Importer:      getImporter(),
		ReadContext:   resourceAzureCloudServiceDeploymentTargetRead,
		Schema:        getAzureCloudServiceDeploymentTargetSchema(),
		UpdateContext: resourceAzureCloudServiceDeploymentTargetUpdate,
	}
}

func resourceAzureCloudServiceDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAzureCloudServiceDeploymentTarget(d)

	log.Printf("[INFO] creating Azure cloud service deployment target: %#v", deploymentTarget)

	client := m.(*client.Client)
	createdDeploymentTarget, err := machines.Add(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setAzureCloudServiceDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure cloud service deployment target created (%s)", d.Id())
	return nil
}

func resourceAzureCloudServiceDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure cloud service deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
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

	if err := setAzureCloudServiceDeploymentTarget(ctx, d, deploymentTarget); err != nil {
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
	updatedDeploymentTarget, err := machines.Update(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setAzureCloudServiceDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure cloud service deployment target updated (%s)", d.Id())
	return nil
}
