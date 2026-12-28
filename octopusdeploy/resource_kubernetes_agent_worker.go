package octopusdeploy

import (
	"context"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceKubernetesAgentWorker() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceKubernetesAgentWorkerCreate,
		DeleteContext: resourceKubernetesAgentWorkerDelete,
		Description:   "This resource manages Kubernetes agent workers in Octopus Deploy. Import takes the ID of the worker (`Workers-123`), or `<space-id>:<worker-id>` for a worker outside the space of the provider.",
		Importer:      &schema.ResourceImporter{StateContext: importKubernetesAgentWorker},
		ReadContext:   resourceKubernetesAgentWorkerRead,
		Schema:        getKubernetesAgentWorkerSchemaForResource(),
		UpdateContext: resourceKubernetesAgentWorkerUpdate,
	}
}

func importKubernetesAgentWorker(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "WorkerId", "Workers-1")
}

func resourceKubernetesAgentWorkerCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	worker := expandKubernetesAgentWorker(d)

	log.Printf("[INFO] creating Kubernetes agent worker: %s", worker.Name)

	client := m.(*client.Client)
	createdWorker, err := workers.Add(client, worker)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set the ID first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdWorker.GetID())

	if err := setKubernetesAgentWorker(d, createdWorker); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes agent worker created (%s)", d.Id())
	return nil
}

func resourceKubernetesAgentWorkerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)
	worker, err := workers.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "kubernetes tentacle worker")
	}

	// An import can name the machine in another case; the ID is spelled as Octopus answers it.
	if err := setKubernetesAgentWorker(d, worker); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceKubernetesAgentWorkerDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)
	if err := workers.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A worker that is already gone is deleted. A destroy that runs against a
		// state whose worker was removed in Octopus would otherwise fail.
		if !errors.IsNotFound(err) {
			return diag.FromErr(err)
		}
	}

	d.SetId("")
	return nil
}

func resourceKubernetesAgentWorkerUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating Kubernetes agent worker (%s)", d.Id())

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	worker := expandKubernetesAgentWorker(d)
	client := m.(*client.Client)
	worker.ID = d.Id()

	// The write replaces the whole worker, and the state is as old as the plan: a
	// machine policy assigned in Octopus since the refresh would be reverted when
	// the configuration leaves machine_policy_id out.
	if configuredValue(d.GetRawConfig(), "machine_policy_id").IsNull() {
		current, err := workers.GetByID(client, d.Get("space_id").(string), d.Id())
		if err != nil {
			return diag.FromErr(err)
		}
		worker.MachinePolicyID = current.MachinePolicyID
	}

	updatedWorker, err := workers.Update(client, worker)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	if err := setKubernetesAgentWorker(d, updatedWorker); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Kubernetes agent worker updated (%s)", d.Id())
	return nil
}

// setKubernetesAgentWorker writes the worker Octopus answered to the state, so that
// create, read and update all leave the same values behind, including the ones only
// the server knows (the space, the machine policy and the agent details).
func setKubernetesAgentWorker(d *schema.ResourceData, worker *machines.Worker) error {
	flattenedWorker, err := flattenKubernetesAgentWorker(worker)
	if err != nil {
		return err
	}
	delete(flattenedWorker, "id")

	if err := setAttributes(d, flattenedWorker); err != nil {
		return err
	}

	d.SetId(worker.GetID())
	return nil
}
