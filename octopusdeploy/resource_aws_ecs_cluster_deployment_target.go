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
		Description:   "This resource manages Amazon ECS cluster deployment targets in Octopus Deploy.",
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

	if err := setAwsEcsClusterDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(createdDeploymentTarget.GetID())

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

	deploymentTarget := expandAwsEcsClusterDeploymentTarget(d)
	client := m.(*client.Client)
	updatedDeploymentTarget, err := machines.Update(client, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAwsEcsClusterDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Amazon ECS cluster deployment target updated (%s)", d.Id())
	return nil
}
