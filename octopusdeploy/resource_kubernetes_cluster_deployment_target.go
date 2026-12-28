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

func resourceKubernetesClusterDeploymentTarget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceKubernetesClusterDeploymentTargetCreate,
		CustomizeDiff: planTenantScope,
		DeleteContext: resourceKubernetesClusterDeploymentTargetDelete,
		Description: "This resource manages Kubernetes cluster deployment targets in Octopus Deploy. A Kubernetes cluster deployment target stands for a cluster rather than a machine, so nothing is installed on it.\n" +
			"\n" +
			"The cluster is reached with the account or certificate the endpoint names, so `cluster_url` must not carry credentials, which Octopus would store and answer back verbatim.\n" +
			"\n" +
			"Steps for the target run on a worker of `default_worker_pool_id`, unless the step names a worker pool other than the default one. When it is left out, a new target has no pool and its steps run on the default worker pool of the space, which is the Octopus Server itself when that pool has no workers.\n" +
			"\n" +
			"What the configuration leaves out stays as it is in Octopus, except `default_worker_pool_id`, which a new target leaves empty.\n" +
			"\n" +
			"Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importKubernetesClusterDeploymentTarget},
		ReadContext:   resourceKubernetesClusterDeploymentTargetRead,
		Schema:        getKubernetesClusterDeploymentTargetSchemaForResource(),
		UpdateContext: resourceKubernetesClusterDeploymentTargetUpdate,
	}
}

func resourceKubernetesClusterDeploymentTargetCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	deploymentTarget := expandKubernetesClusterDeploymentTarget(d)

	// Never log the endpoint: it holds the cluster certificate and the client certificate
	// as plain text.
	log.Printf("[INFO] creating Kubernetes cluster deployment target: %s", deploymentTarget.Name)

	client := m.(*client.Client)
	warnings, err := checkKubernetesClusterDeploymentTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	createdDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Add(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdDeploymentTarget.GetID())

	if err := setKubernetesClusterDeploymentTarget(ctx, d, createdDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes cluster deployment target created (%s)", d.Id())
	return warnings
}

func resourceKubernetesClusterDeploymentTargetDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Kubernetes cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	if err := machines.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A target that is already gone is deleted.
		return errors.ProcessApiError(ctx, d, err, "Kubernetes cluster deployment target")
	}

	d.SetId("")

	log.Printf("[INFO] Kubernetes cluster deployment target deleted")
	return nil
}

func resourceKubernetesClusterDeploymentTargetRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Kubernetes cluster deployment target (%s)", d.Id())

	client := m.(*client.Client)
	deploymentTarget, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Kubernetes cluster deployment target")
	}

	if err := setKubernetesClusterDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes cluster deployment target read (%s)", d.Id())
	return nil
}

func resourceKubernetesClusterDeploymentTargetUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Kubernetes cluster deployment target (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	deploymentTarget := expandKubernetesClusterDeploymentTarget(d)
	client := m.(*client.Client)

	current, err := machines.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := keepUnnamedKubernetesClusterValues(d, deploymentTarget, current); err != nil {
		return diag.FromErr(err)
	}

	warnings, err := checkKubernetesClusterDeploymentTarget(client, d, deploymentTarget)
	if err != nil {
		return diag.FromErr(err)
	}

	updatedDeploymentTarget, err := writeDeploymentTarget(ctx, deploymentTarget, func(target *machines.DeploymentTarget) (*machines.DeploymentTarget, error) {
		return machines.Update(client, target)
	})
	if err != nil {
		return diag.FromErr(err)
	}

	warnings = append(warnings, warnAboutRemovedKubernetesWorkerPool(deploymentTarget, current)...)

	d.Partial(false)
	if err := setKubernetesClusterDeploymentTarget(ctx, d, updatedDeploymentTarget); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes cluster deployment target updated (%s)", d.Id())
	return warnings
}
