package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandStaticWorkerPool(d *schema.ResourceData) *workerpools.StaticWorkerPool {
	name := d.Get("name").(string)

	dynamicWorkerPool := workerpools.NewStaticWorkerPool(name)
	dynamicWorkerPool.ID = d.Id()

	if v, ok := d.GetOk("can_add_workers"); ok {
		dynamicWorkerPool.CanAddWorkers = v.(bool)
	}

	if v, ok := d.GetOk("description"); ok {
		dynamicWorkerPool.Description = v.(string)
	}

	if v, ok := d.GetOk("is_default"); ok {
		dynamicWorkerPool.IsDefault = v.(bool)
	}

	if v, ok := d.GetOk("sort_order"); ok {
		dynamicWorkerPool.SortOrder = v.(int)
	}

	if v, ok := d.GetOk("space_id"); ok {
		dynamicWorkerPool.SpaceID = v.(string)
	}

	return dynamicWorkerPool
}

func getStaticWorkerPoolSchema() map[string]*schema.Schema {
	nameSchema := getNameSchema(true)
	nameSchema.Description = "The name of this static worker pool."

	return map[string]*schema.Schema{
		"can_add_workers": {
			Computed:    true,
			Description: "Whether workers can be added to this worker pool. Octopus reports `true` for a static worker pool, and it cannot be set from Terraform.",
			Type:        schema.TypeBool,
		},
		"description": getDescriptionSchema("static worker pool"),
		"id":          getIDSchema(),
		"is_default": {
			Description: "Whether this is the default worker pool of the space. Setting it to `true` makes this pool the default and sets the previous default to `false`. Only one static or dynamic pool of a space can have `true`. Octopus refuses to set the default pool to `false` (the default can only move to another pool), and refuses to delete the default pool, so a pool that is the default cannot be destroyed through this resource.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"name": nameSchema,
		"sort_order": {
			Computed:    true,
			Description: "The order number to sort a static worker pool. Octopus only stores it when the pool is created: an update that changes it is accepted, but Octopus keeps the stored value, so the next plan shows the same difference again. Use `octopusdeploy_worker_pool_sort_order` to reorder pools.",
			Optional:    true,
			Type:        schema.TypeInt,
		},
		"space_id": getSpaceIDSchema(),
	}
}

func setStaticWorkerPool(ctx context.Context, d *schema.ResourceData, staticWorkerPool *workerpools.StaticWorkerPool) error {
	if err := setAttributes(d, map[string]interface{}{
		"can_add_workers": staticWorkerPool.CanAddWorkers,
		"description":     staticWorkerPool.Description,
		"is_default":      staticWorkerPool.IsDefault,
		"name":            staticWorkerPool.Name,
		"space_id":        staticWorkerPool.SpaceID,
		"sort_order":      staticWorkerPool.SortOrder,
	}); err != nil {
		return err
	}

	d.SetId(staticWorkerPool.GetID())

	return nil
}
