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

func resourceCloudRegionDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCloudRegionDeploymentTargetCreate,
		DeleteContext: resourceCloudRegionDeploymentTargetDelete,
		Description:   "This resource manages cloud region deployment targets in Octopus Deploy. A cloud region target is a virtual target standing for a region rather than a machine: Octopus never health-checks one (`health_status` is `Healthy` and `has_latest_calamari` and `is_in_process` are both true although nothing ever connects to it), it contributes no variables, package steps are skipped against it, and it is exempt from the licensed target count. It has no endpoint settings of its own beyond `default_worker_pool_id`, and no account can be attached - Octopus drops any account named on the endpoint. The `endpoint` block cannot be used here: `communication_style = \"CloudRegion\"` is refused while planning because the block validates against a list of styles that omits it (Octopus itself stores a cloud region target with communication style `None`), and a block naming `None` is never sent, which leaves that block in every later plan. A target name must be unique in the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - is capped at 200 characters (`Display name length cannot be larger than 200.`), may never be `all`, and is trimmed as Octopus stores it, so a padded name sits in every plan silently. Octopus keeps `roles`, `environments` and `tenants` in relational tables and answers them in an order of its own - `roles` alphabetically ignoring case, and the ids by number from the create and from every read of a target that has never been modified, but in the order the last update sent once one has run - so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. `tenant_tags` keeps the order it is given. A role differing from one already used in the space only in capitalisation is answered with the spelling the space holds first - and can be refused outright with the `TargetTag` tracking failure - so a differently-cased role never converges. `machine_policy_id` must name a policy in the space, otherwise the write is refused with `Resource is not found or it doesn't exist in the current space context.`, but Octopus keeps the stored policy for a write that names none, so removing the attribute from the configuration does not clear it; removing `default_worker_pool_id` does clear the pool, and omitting `is_disabled` re-enables the target. Naming tenants or tenant tags while asking for `Untenanted` is answered with `Tenanted` and never converges, while `Tenanted` naming neither is refused with `You must associate this item with tenants to use Tenanted deployment mode.`",
		Importer:      getImporter(),
		ReadContext:   resourceCloudRegionDeploymentTargetRead,
		Schema:        getCloudRegionDeploymentTargetSchema(),
		UpdateContext: resourceCloudRegionDeploymentTargetUpdate,
	}
}

func resourceCloudRegionDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandCloudRegionDeploymentTarget(d)

	log.Printf("[INFO] creating cloud region deployment target: %#v", deploymentTarget)

	client := m.(*client.Client)
	createdDeploymentTarget, err := machines.Add(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setCloudRegionDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] cloud region deployment target created (%s)", d.Id())
	return nil
}

func resourceCloudRegionDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting cloud region deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] cloud region deployment target deleted")
	return nil
}

func resourceCloudRegionDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading cloud region deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "cloud region deployment target")
	}

	if err := setCloudRegionDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] cloud region deployment target read (%s)", d.Id())
	return nil
}

func resourceCloudRegionDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating cloud region deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandCloudRegionDeploymentTarget(d)
	client := m.(*client.Client)
	updatedDeploymentTarget, err := machines.Update(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setCloudRegionDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] cloud region deployment target updated (%s)", d.Id())
	return nil
}
