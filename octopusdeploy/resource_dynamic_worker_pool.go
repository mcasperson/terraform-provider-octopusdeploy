package octopusdeploy

import (
	"context"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceDynamicWorkerPool() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDynamicWorkerPoolCreate,
		CustomizeDiff: planDynamicWorkerPool,
		DeleteContext: resourceDynamicWorkerPoolDelete,
		Description:   "This resource manages dynamic worker pools in Octopus Deploy. The workers of such a pool are provided by Octopus Cloud, so a self-hosted server refuses it.",
		Importer:      &schema.ResourceImporter{StateContext: importDynamicWorkerPool},
		ReadContext:   resourceDynamicWorkerPoolRead,
		Schema:        getDynamicWorkerPoolSchema(),
		UpdateContext: resourceDynamicWorkerPoolUpdate,
	}
}

func resourceDynamicWorkerPoolCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	workerPool := expandDynamicWorkerPool(d)

	log.Printf("[INFO] creating dynamic worker pool: %#v", workerPool)

	client := m.(*client.Client)
	var createdWorkerPool workerpools.IWorkerPool
	err := writeWorkerPool(ctx, client, workerPool.SpaceID, func() (err error) {
		createdWorkerPool, err = workerpools.Add(client, workerPool)
		return err
	})
	if err != nil {
		return diag.FromErr(err)
	}

	// the pool exists from here on, so a later error must not lose its ID
	d.SetId(createdWorkerPool.GetID())

	dynamicWorkerPool, err := internal.AsWorkerPool[*workerpools.DynamicWorkerPool](createdWorkerPool)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setDynamicWorkerPool(ctx, d, dynamicWorkerPool); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] dynamic worker pool created (%s)", d.Id())
	return deprecatedWorkerTypeWarnings(client, dynamicWorkerPool)
}

func resourceDynamicWorkerPoolDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting dynamic worker pool (%s)", d.Id())
	spaceID := d.Get("space_id").(string)

	client := m.(*client.Client)
	if err := deleteWorkerPool(ctx, client, spaceID, d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] dynamic worker pool deleted")
	return nil
}

func resourceDynamicWorkerPoolRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading dynamic worker pool (%s)", d.Id())

	spaceID := d.Get("space_id").(string)
	client := m.(*client.Client)
	workerPoolResource, err := workerpools.GetByID(client, spaceID, d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "dynamic worker pool")
	}

	dynamicWorkerPool, err := internal.AsWorkerPool[*workerpools.DynamicWorkerPool](workerPoolResource)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setDynamicWorkerPool(ctx, d, dynamicWorkerPool); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] dynamic worker pool read (%s)", d.Id())
	return nil
}

func resourceDynamicWorkerPoolUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	workerPool := expandDynamicWorkerPool(d)
	typeChanges := d.HasChange("worker_type")
	if !typeChanges {
		// Octopus checks every image it is sent, also one that the pool already has. Without
		// this, a pool whose image was retired could not be changed at all.
		workerPool.WorkerType = ""
	}

	log.Printf("[INFO] updating dynamic worker pool (%s)", d.Id())

	client := m.(*client.Client)
	var updatedWorkerPool workerpools.IWorkerPool
	err := writeWorkerPool(ctx, client, workerPool.SpaceID, func() (err error) {
		if configuredValue(d.GetRawConfig(), "is_default").IsNull() {
			// The state is as old as the plan, and the default can have moved since.
			current, err := workerpools.GetByID(client, workerPool.SpaceID, d.Id())
			if err != nil {
				return err
			}
			workerPool.IsDefault = current.GetIsDefault()
		}
		updatedWorkerPool, err = workerpools.Update(client, workerPool)
		return err
	})
	if err != nil {
		return diag.FromErr(err)
	}

	dynamicWorkerPool, err := internal.AsWorkerPool[*workerpools.DynamicWorkerPool](updatedWorkerPool)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setDynamicWorkerPool(ctx, d, dynamicWorkerPool); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] dynamic worker pool updated (%s)", d.Id())
	if typeChanges {
		return deprecatedWorkerTypeWarnings(client, dynamicWorkerPool)
	}
	return nil
}
