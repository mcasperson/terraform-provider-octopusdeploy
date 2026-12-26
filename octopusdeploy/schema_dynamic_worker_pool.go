package octopusdeploy

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandDynamicWorkerPool(d *schema.ResourceData) *workerpools.DynamicWorkerPool {
	dynamicWorkerPool := workerpools.NewDynamicWorkerPool(strings.TrimSpace(d.Get("name").(string)), d.Get("worker_type").(string))
	dynamicWorkerPool.ID = d.Id()
	dynamicWorkerPool.Description = strings.TrimSpace(d.Get("description").(string))
	dynamicWorkerPool.IsDefault = d.Get("is_default").(bool)
	dynamicWorkerPool.SortOrder = d.Get("sort_order").(int)
	dynamicWorkerPool.SpaceID = d.Get("space_id").(string)

	return dynamicWorkerPool
}

func getDynamicWorkerPoolSchema() map[string]*schema.Schema {
	attributes := map[string]*schema.Schema{
		"can_add_workers": {
			Computed:    true,
			Description: "Whether workers can be added to this worker pool. This is always `false`, because Octopus Cloud provides the workers.",
			Type:        schema.TypeBool,
		},
		"description": getDescriptionSchema("dynamic worker pool"),
		"id":          getIDSchema(),
		"is_default": {
			Computed:    true,
			Description: "Whether this is the default worker pool of the space, on which every step runs that names no worker pool. `true` takes the default away from the pool that has it. Only one pool of a space can have `true`. When this is left out, a new pool is not the default, and an existing one stays as it is in Octopus. A space always needs a default, so Octopus refuses `false` for the default pool, and refuses to delete it, until another pool is the default.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"name": getNameSchema(true),
		"sort_order": {
			Computed:         true,
			Description:      "The position of a new worker pool in the lists of Octopus. Octopus puts the pool at the end for `0` or less. It only uses this when it creates the pool, so a later change has no effect and is not planned. Use `octopusdeploy_worker_pool_sort_order` to reorder existing pools.",
			DiffSuppressFunc: func(_, _, _ string, d *schema.ResourceData) bool { return d.Id() != "" },
			Optional:         true,
			Type:             schema.TypeInt,
		},
		"space_id": getSpaceIDSchema(),
		"worker_type": {
			Description:      "The image of the workers, such as `UbuntuDefault`, `Ubuntu2404`, `WindowsDefault` or `Windows2022`. Octopus Cloud decides which images there are, and lists them at `/api/<space-id>/workerpools/dynamicworkertypes`. The names are case-sensitive. A pool can keep an image that Octopus no longer offers, but its steps then fail.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateWorkerType,
		},
	}
	attributes["description"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["name"].Description = "The name of this worker pool. It is unique in the space, has at most 50 characters and no `/`, `{` or `}`."
	attributes["name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["name"].ValidateDiagFunc = validateWorkerPoolName
	attributes["space_id"].Description = "The ID of the space of the worker pool. A new value replaces the pool."
	attributes["space_id"].DiffSuppressFunc = suppressCaseDifference

	return attributes
}

func setDynamicWorkerPool(ctx context.Context, d *schema.ResourceData, dynamicWorkerPool *workerpools.DynamicWorkerPool) error {
	if err := setAttributes(d, map[string]interface{}{
		"can_add_workers": dynamicWorkerPool.CanAddWorkers,
		"description":     dynamicWorkerPool.Description,
		"is_default":      dynamicWorkerPool.IsDefault,
		"name":            dynamicWorkerPool.Name,
		"space_id":        dynamicWorkerPool.SpaceID,
		"sort_order":      dynamicWorkerPool.SortOrder,
		"worker_type":     dynamicWorkerPool.WorkerType,
	}); err != nil {
		return err
	}

	d.SetId(dynamicWorkerPool.GetID())

	return nil
}
