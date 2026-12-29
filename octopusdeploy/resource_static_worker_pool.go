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

func resourceStaticWorkerPool() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceStaticWorkerPoolCreate,
		CustomizeDiff: planStaticWorkerPool,
		DeleteContext: resourceStaticWorkerPoolDelete,
		Description:   "This resource manages static worker pools in Octopus Deploy.",
		Importer:      &schema.ResourceImporter{StateContext: importDynamicWorkerPool},
		ReadContext:   resourceStaticWorkerPoolRead,
		Schema:        getStaticWorkerPoolSchema(),
		UpdateContext: resourceStaticWorkerPoolUpdate,
	}
}

func resourceStaticWorkerPoolCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	workerPool := expandStaticWorkerPool(d)

	log.Printf("[INFO] creating static worker pool: %#v", workerPool)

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

	staticWorkerPool, err := internal.AsWorkerPool[*workerpools.StaticWorkerPool](createdWorkerPool)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setStaticWorkerPool(ctx, d, staticWorkerPool); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] static worker pool created (%s)", d.Id())
	return nil
}

func resourceStaticWorkerPoolDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting static worker pool (%s)", d.Id())
	spaceID := d.Get("space_id").(string)

	client := m.(*client.Client)
	if err := deleteWorkerPool(ctx, client, spaceID, d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] static worker pool deleted")
	return nil
}

func resourceStaticWorkerPoolRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading static worker pool (%s)", d.Id())
	spaceID := d.Get("space_id").(string)

	client := m.(*client.Client)
	workerPoolResource, err := workerpools.GetByID(client, spaceID, d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "static worker pool")
	}

	staticWorkerPool, err := internal.AsWorkerPool[*workerpools.StaticWorkerPool](workerPoolResource)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setStaticWorkerPool(ctx, d, staticWorkerPool); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] static worker pool read (%s)", d.Id())
	return nil
}

func resourceStaticWorkerPoolUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	workerPool := expandStaticWorkerPool(d)

	log.Printf("[INFO] updating static worker pool (%s)", d.Id())

	client := m.(*client.Client)
	var updatedWorkerPool workerpools.IWorkerPool
	err := writeWorkerPool(ctx, client, workerPool.SpaceID, func() (err error) {
		if configuredValue(d.GetRawConfig(), "is_default").IsNull() || configuredValue(d.GetRawConfig(), "description").IsNull() {
			// The state is as old as the plan, and either can have moved since.
			// Preserve what Octopus holds rather than sending the zero value.
			current, err := workerpools.GetByID(client, workerPool.SpaceID, d.Id())
			if err != nil {
				return err
			}
			if configuredValue(d.GetRawConfig(), "is_default").IsNull() {
				workerPool.IsDefault = current.GetIsDefault()
			}
			if configuredValue(d.GetRawConfig(), "description").IsNull() {
				workerPool.Description = current.GetDescription()
			}
		}
		updatedWorkerPool, err = workerpools.Update(client, workerPool)
		return err
	})
	if err != nil {
		return diag.FromErr(err)
	}

	staticWorkerPool, err := internal.AsWorkerPool[*workerpools.StaticWorkerPool](updatedWorkerPool)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setStaticWorkerPool(ctx, d, staticWorkerPool); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] static worker pool updated (%s)", d.Id())
	return nil
}
