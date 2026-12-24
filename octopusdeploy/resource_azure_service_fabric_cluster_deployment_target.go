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

func resourceAzureServiceFabricClusterDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureServiceFabricClusterDeploymentTargetCreate,
		DeleteContext: resourceAzureServiceFabricClusterDeploymentTargetDelete,
		Description:   "This resource manages Azure Service Fabric cluster deployment targets in Octopus Deploy. A target name is unique within the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - and both `environments` and `roles` must name at least one thing. Octopus keeps a target's `roles` and `environments` in relational tables rather than in the target document: it answers `roles` alphabetically ignoring case, whatever order was sent, and answers the environment ids by number after a create but in the order a later update sent them. Write each of those lists in the order Octopus reports it - `roles` alphabetically, environment ids by number - because a configuration written any other way leaves that attribute in every plan, and roles written out of that order never reach an empty plan at all. A role name that differs only in case from a role another target in the space already uses is refused with `The instance of entity type 'TargetTag' cannot be tracked ...`, because roles are space-wide tags. `security_mode` decides which credentials Octopus requires: none for `Unsecure`, which is the value when it is omitted, a thumbprint plus a client certificate variable for `SecureClientCertificate`, and the `UserCredential` type with a username and a password for `SecureAzureAD`. Octopus health-checks a target as soon as it is added, so `health_status`, `status_summary` and `has_latest_calamari` change shortly after the apply that creates it. The `endpoint` block listed below is a legacy compatibility block that this resource ignores, and writing it fails while planning because `AzureServiceFabricCluster` is not one of the accepted `communication_style` values.",
		Importer:      getImporter(),
		ReadContext:   resourceAzureServiceFabricClusterDeploymentTargetRead,
		Schema:        getAzureServiceFabricClusterDeploymentTargetSchema(),
		UpdateContext: resourceAzureServiceFabricClusterDeploymentTargetUpdate,
	}
}

func resourceAzureServiceFabricClusterDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAzureServiceFabricClusterDeploymentTarget(d)

	log.Printf("[INFO] creating Azure service fabric cluster deployment target: %#v", deploymentTarget)

	client := m.(*client.Client)
	createdDeploymentTarget, err := machines.Add(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setAzureServiceFabricClusterDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service fabric cluster deployment target created (%s)", d.Id())
	return nil
}

func resourceAzureServiceFabricClusterDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure service fabric cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] Azure service fabric cluster deployment target deleted")
	return nil
}

func resourceAzureServiceFabricClusterDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure service fabric cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Azure service fabric cluster deployment target")
	}

	if err := setAzureServiceFabricClusterDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service fabric cluster deployment target read (%s)", d.Id())
	return nil
}

func resourceAzureServiceFabricClusterDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Azure service fabric cluster deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandAzureServiceFabricClusterDeploymentTarget(d)
	client := m.(*client.Client)
	updatedDeploymentTarget, err := machines.Update(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setAzureServiceFabricClusterDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service fabric cluster deployment target updated (%s)", d.Id())
	return nil
}
