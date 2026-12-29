package octopusdeploy

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandStaticWorkerPool(d *schema.ResourceData) *workerpools.StaticWorkerPool {
	// GetOk drops explicit false/0/"" values, so read directly: an explicit
	// is_default = false or sort_order = 0 must reach Octopus as written.
	staticWorkerPool := workerpools.NewStaticWorkerPool(strings.TrimSpace(d.Get("name").(string)))
	staticWorkerPool.ID = d.Id()
	staticWorkerPool.Description = strings.TrimSpace(d.Get("description").(string))
	staticWorkerPool.IsDefault = d.Get("is_default").(bool)
	staticWorkerPool.SortOrder = d.Get("sort_order").(int)
	staticWorkerPool.SpaceID = d.Get("space_id").(string)
	return staticWorkerPool
}

func getStaticWorkerPoolSchema() map[string]*schema.Schema {
	nameSchema := getNameSchema(true)
	nameSchema.Description = "The name of this static worker pool. It is unique in the space, has at most 50 characters and no `/`, `{` or `}`."
	nameSchema.DiffSuppressFunc = suppressSurroundingWhiteSpace
	nameSchema.ValidateDiagFunc = validateWorkerPoolName

	descriptionSchema := getDescriptionSchema("static worker pool")
	descriptionSchema.DiffSuppressFunc = suppressSurroundingWhiteSpace

	spaceIDSchema := getSpaceIDSchema()
	spaceIDSchema.Description = "The ID of the space of the worker pool. A new value replaces the pool."
	spaceIDSchema.DiffSuppressFunc = suppressCaseDifference

	return map[string]*schema.Schema{
		"can_add_workers": {
			Computed:    true,
			Description: "Whether workers can be added to this worker pool. Octopus reports `true` for a static worker pool, and it cannot be set from Terraform.",
			Type:        schema.TypeBool,
		},
		"description": descriptionSchema,
		"id":          getIDSchema(),
		"is_default": {
			Computed:    true,
			Description: "Whether this is the default worker pool of the space, on which every step runs that names no worker pool. Setting it to `true` makes this pool the default and sets the previous default to `false`. Only one static or dynamic pool of a space can have `true`. When this is left out, a new pool is not the default, and an existing one stays as it is in Octopus. Octopus refuses to set the default pool to `false` (the default can only move to another pool), and refuses to delete the default pool, so a pool that is the default cannot be destroyed through this resource.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"name": nameSchema,
		"sort_order": {
			Computed:         true,
			Description:      "The position of a new worker pool in the lists of Octopus. Octopus puts the pool at the end for `0` or less. It only uses this when it creates the pool, so a later change has no effect and is not planned. Use `octopusdeploy_worker_pool_sort_order` to reorder existing pools.",
			DiffSuppressFunc: func(_, _, _ string, d *schema.ResourceData) bool { return d.Id() != "" },
			Optional:         true,
			Type:             schema.TypeInt,
		},
		"space_id": spaceIDSchema,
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
