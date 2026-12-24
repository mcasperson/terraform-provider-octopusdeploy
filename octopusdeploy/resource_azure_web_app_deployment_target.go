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

func resourceAzureWebAppDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureWebAppDeploymentTargetCreate,
		DeleteContext: resourceAzureWebAppDeploymentTargetDelete,
		Description:   "This resource manages Azure web app deployment targets in Octopus Deploy. A target name must be unique in the space and at most 200 characters - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - and `environments` and `roles` must each name at least one item. Only an Azure service principal account or an Azure OpenID Connect account can back the target. Octopus keeps a target's `roles`, `environments` and `tenants` in relational tables and answers them in an order of its own (a plain read returns `roles` alphabetically ignoring case, and the ids numerically), while the create and modify responses echo the order that was sent, so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. `tenant_tags` keeps the order it is given. A target that names tenants or tenant tags cannot be `Untenanted` - Octopus keeps the mode it already holds (`Tenanted` when the target was `Untenanted`, otherwise that existing mode) and reports nothing, so such a configuration never converges - while `Tenanted` with neither is refused. Octopus health-checks a new target within seconds, so `health_status` and `status_summary` report a failed check until a real web app answers, and `status` stays empty.",
		Importer:      getImporter(),
		ReadContext:   resourceAzureWebAppDeploymentTargetRead,
		Schema:        getAzureWebAppDeploymentTargetSchema(),
		UpdateContext: resourceAzureWebAppDeploymentTargetUpdate,
	}
}

func resourceAzureWebAppDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAzureWebAppDeploymentTarget(d)

	log.Printf("[INFO] creating Azure web app deployment target: %#v", deploymentTarget)

	client := m.(*client.Client)
	createdDeploymentTarget, err := machines.Add(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setAzureWebAppDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure web app deployment target created (%s)", d.Id())
	return nil
}

func resourceAzureWebAppDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure web app deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] Azure web app deployment target deleted")
	return nil
}

func resourceAzureWebAppDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure web app deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Azure web app deployment target")
	}

	if err := setAzureWebAppDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure web app deployment target read (%s)", d.Id())
	return nil
}

func resourceAzureWebAppDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Azure web app deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandAzureWebAppDeploymentTarget(d)
	client := m.(*client.Client)
	updatedDeploymentTarget, err := machines.Update(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setAzureWebAppDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure web app deployment target updated (%s)", d.Id())
	return nil
}
