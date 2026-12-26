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

func resourceAzureServiceFabricClusterDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureServiceFabricClusterDeploymentTargetCreate,
		CustomizeDiff: planAzureServiceFabricClusterDeploymentTarget,
		DeleteContext: resourceAzureServiceFabricClusterDeploymentTargetDelete,
		Description: "This resource manages Azure Service Fabric cluster deployment targets in Octopus Deploy. A target name must be unique in the space.\n" +
			"\n" +
			"`security_mode` decides how Octopus connects to the cluster, and which credentials it needs:\n" +
			"\n" +
			"| `security_mode` | Required attributes |\n" +
			"|---|---|\n" +
			"| `Unsecure` (default) | none. Octopus does not check the certificate of the cluster, and the provider warns about credentials that are set but not used. |\n" +
			"| `SecureClientCertificate` | `server_certificate_thumbprint` and `client_certificate_variable` |\n" +
			"| `SecureAzureAD` | `server_certificate_thumbprint`, `aad_credential_type = \"UserCredential\"`, `aad_user_credential_username` and `aad_user_credential_password` |\n" +
			"\n" +
			"What the configuration leaves out stays as it is in Octopus, except `aad_user_credential_password` and `aad_client_credential_secret`, which are removed. " +
			"A change of `security_mode` also clears the credentials that the new mode does not use, unless the configuration names them. Set a text to `\"\"` to clear it.\n" +
			"\n" +
			"Octopus checks the health of a target as soon as it is added, so `health_status`, `status_summary` and `has_latest_calamari` change shortly after the apply that creates it. " +
			"Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importAzureServiceFabricClusterDeploymentTarget},
		ReadContext:   resourceAzureServiceFabricClusterDeploymentTargetRead,
		Schema:        getAzureServiceFabricClusterDeploymentTargetResourceSchema(),
		UpdateContext: resourceAzureServiceFabricClusterDeploymentTargetUpdate,
	}
}

func importAzureServiceFabricClusterDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}

func resourceAzureServiceFabricClusterDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAzureServiceFabricClusterDeploymentTarget(d)

	log.Printf("[INFO] creating Azure service fabric cluster deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	warnings, err := checkServiceFabricTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	createdDeploymentTarget, err := addServiceFabricTarget(ctx, client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setAzureServiceFabricClusterDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service fabric cluster deployment target created (%s)", d.Id())
	return warnings
}

func resourceAzureServiceFabricClusterDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure service fabric cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "Azure service fabric cluster deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] Azure service fabric cluster deployment target deleted")
	return nil
}

func resourceAzureServiceFabricClusterDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure service fabric cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := getServiceFabricTarget(client, d.Get("space_id").(string), d.Id())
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

	current, err := getServiceFabricTarget(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if _, err := internal.AsEndpoint[*machines.AzureServiceFabricEndpoint](current.GetID(), current.Endpoint); err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedServiceFabricValues(d.GetRawConfig(), deploymentTarget, current)
	if err := keepUnknownServiceFabricPassword(d, deploymentTarget, current); err != nil {
		return diag.FromErr(err)
	}

	warnings, err := checkServiceFabricTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	updatedDeploymentTarget, err := updateServiceFabricTarget(ctx, client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setAzureServiceFabricClusterDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service fabric cluster deployment target updated (%s)", d.Id())
	return warnings
}
