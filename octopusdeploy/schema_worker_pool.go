package octopusdeploy

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func flattenWorkerPool(workerPool *workerpools.WorkerPoolResource) map[string]interface{} {
	if workerPool == nil {
		return nil
	}

	return map[string]interface{}{
		"can_add_workers":  workerPool.CanAddWorkers,
		"description":      workerPool.Description,
		"id":               workerPool.GetID(),
		"is_default":       workerPool.IsDefault,
		"name":             workerPool.GetName(),
		"space_id":         workerPool.SpaceID,
		"sort_order":       workerPool.SortOrder,
		"worker_pool_type": workerPool.WorkerPoolType,
		"worker_type":      workerPool.WorkerType,
	}
}

func getWorkerPoolDataSchema() map[string]*schema.Schema {
	dataSchema := getWorkerPoolSchema()
	setDataSchema(&dataSchema)

	return map[string]*schema.Schema{
		"ids": {
			Description: "A filter to search by a list of IDs. Octopus matches an ID without regard to case. An element that is blank is refused here: Octopus drops empty elements, and a filter of nothing but empty elements would answer every worker pool in the space.",
			Elem: &schema.Schema{
				Type:             schema.TypeString,
				ValidateDiagFunc: validateWorkerPoolQueryID,
			},
			Optional: true,
			Type:     schema.TypeList,
		},
		"name": {
			Description: "A filter to search by name. The match is exact and without regard to case, as Octopus answers it. A configuration that also pages gets the matches within the page it asked for.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"partial_name": {
			Description: "A filter to search by a partial match of a name, without regard to case. An asterisk is an ordinary character, not a wildcard.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"skip": {
			Description:      "A filter to specify the number of items to skip in the response. With neither skip nor take the read asks for the whole collection; Octopus otherwise answers a first page of 10.",
			Optional:         true,
			Type:             schema.TypeInt,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, workerPoolsInt32Max)),
		},
		"take": {
			Description:      "A filter to specify the number of items to take (or return) in the response. 0 asks for no items; leaving the attribute out asks for the whole collection.",
			Optional:         true,
			Type:             schema.TypeInt,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, workerPoolsInt32Max)),
		},
		"space_id": {
			Description:      "The space ID to read, in the shape Octopus gives it: Spaces-<number>, in any case. A value with a path, a query, a fragment or a dot segment is refused, because the server normalises it and would answer another space.",
			Optional:         true,
			Computed:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateWorkerPoolSpaceID,
		},
		"worker_pools": {
			Computed:    true,
			Description: "A list of worker pools that match the filter(s), in the order the server answers them, which is the order the pools were created.",
			Elem:        &schema.Resource{Schema: dataSchema},
			Optional:    false,
			Type:        schema.TypeList,
		},
	}
}

// validateWorkerPoolQueryID refuses a blank element of the ids filter: Octopus
// drops empty elements, and a filter of nothing but empty elements removes the
// filter altogether and answers every worker pool in the space. A null element
// never reaches this: the SDK refuses it first. The check sits on the element
// because SDK v2 does not run a list-level ValidateDiagFunc.
func validateWorkerPoolQueryID(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) != "" {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Error,
		Summary:       "An element of the ids filter must not be blank or null",
		AttributePath: path,
		Detail:        "Octopus drops an empty element of the ids filter, and a filter of nothing but empty elements removes the filter altogether: the read would answer every worker pool in the space.",
	}}
}

var workerPoolSpaceIDPattern = regexp.MustCompile(`(?i)^spaces-[0-9]+$`)

// validateWorkerPoolSpaceID holds the space ID to the shape Octopus gives it. The
// server normalises a dot segment, a query or a fragment in the path of the
// request, and then answers the worker pools of another space while the plan names
// the one the configuration asked for.
func validateWorkerPoolSpaceID(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok || text == "" || workerPoolSpaceIDPattern.MatchString(text) {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Error,
		Summary:       fmt.Sprintf("The space_id is not a space ID: %q", text),
		AttributePath: path,
		Detail:        "Octopus identifies a space as Spaces-<number>, in any case. A value with a path, a query, a fragment or a dot segment is normalised by the server, which would then answer the worker pools of another space.",
	}}
}

func getWorkerPoolSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"can_add_workers": {
			Computed: true,
			Type:     schema.TypeBool,
		},
		"description": getDescriptionSchema("worker pool"),
		"id":          getIDSchema(),
		"is_default": {
			Optional: true,
			Type:     schema.TypeBool,
		},
		"name": getNameSchema(true),
		"sort_order": {
			Computed:    true,
			Description: "The order number to sort a dynamic worker pool.",
			Optional:    true,
			Type:        schema.TypeInt,
		},
		"space_id": getSpaceIDSchema(),
		"worker_pool_type": {
			Optional: true,
			Type:     schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"DynamicWorkerPool",
				"StaticWorkerPool",
			}, false)),
		},
		"worker_type": {
			Optional: true,
			Type:     schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"Ubuntu1804",
				"Ubuntu2204",
				"Ubuntu2404",
				"UbuntuDefault",
				"Windows2016",
				"Windows2019",
				"Windows2022",
				"Windows2025",
				"WindowsDefault",
			}, false)),
		},
	}
}
