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

func resourceAwsEcsClusterDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAwsEcsClusterDeploymentTargetCreate,
		DeleteContext: resourceAwsEcsClusterDeploymentTargetDelete,
		Description:   "This resource manages Amazon ECS cluster deployment targets in Octopus Deploy. A target name must be unique in the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - and `environments` must name at least one environment. Octopus keeps a target's `roles`, `environments` and `tenants` in relational tables and answers them in an order of its own (a plain read returns `roles` alphabetically ignoring case, and the ids numerically), while the create and modify responses echo the order that was sent, so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. `tenant_tags` keeps the order it is given.",
		Importer:      getImporter(),
		ReadContext:   resourceAwsEcsClusterDeploymentTargetRead,
		Schema:        getAwsEcsClusterDeploymentTargetSchema(),
		UpdateContext: resourceAwsEcsClusterDeploymentTargetUpdate,
	}
}

func resourceAwsEcsClusterDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandAwsEcsClusterDeploymentTarget(d)

	log.Printf("[INFO] creating Amazon ECS cluster deployment target: %#v", deploymentTarget)

	client := m.(*client.Client)
	createdDeploymentTarget, err := machines.Add(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setAwsEcsClusterDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target created (%s)", d.Id())
	return nil
}

func resourceAwsEcsClusterDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Amazon ECS cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] Amazon ECS cluster deployment target deleted")
	return nil
}

func resourceAwsEcsClusterDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Amazon ECS cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Amazon ECS cluster deployment target")
	}

	if err := setAwsEcsClusterDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target read (%s)", d.Id())
	return nil
}

func resourceAwsEcsClusterDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Amazon ECS cluster deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandAwsEcsClusterDeploymentTarget(d)
	client := m.(*client.Client)
	updatedDeploymentTarget, err := machines.Update(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setAwsEcsClusterDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target updated (%s)", d.Id())
	return nil
}
