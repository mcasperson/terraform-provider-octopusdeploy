package octopusdeploy

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceWorkerPools() *schema.Resource {
	return &schema.Resource{
		Description: "Provides information about existing worker pools.",
		ReadContext: dataSourceWorkerPoolsRead,
		Schema:      getWorkerPoolDataSchema(),
	}
}

// workerPoolsInt32Max is the largest skip and take the server accepts; a query
// past it is refused with "is not a valid value for Int32".
const workerPoolsInt32Max = 2147483647

// workerPoolsQueryTemplate is the collection template of the workerpools package of
// go-octopusdeploy, with the name filter the server answers added: the package's
// own template leaves it out, and its WorkerPoolsQuery converts every item through
// the IWorkerPool types, which panic on a WorkerPoolType the pinned library does
// not know. The data source reads WorkerPoolResource documents instead.
const workerPoolsQueryTemplate = "/api/{spaceId}/workerpools{/id}{?skip,ids,take,partialName,name}"

// workerPoolsAllTake is the take of the server's own Page.All link. It asks for
// the whole collection in a single answer.
const workerPoolsAllTake = workerPoolsInt32Max

// workerPoolsDataSourceQuery mirrors workerpools.WorkerPoolsQuery, but holds skip
// and take as strings, so an explicitly configured 0 reaches the server: the typed
// query drops every zero value, and 0 means a different page from no page at all.
type workerPoolsDataSourceQuery struct {
	Skip        string   `uri:"skip,omitempty"`
	Take        string   `uri:"take,omitempty"`
	IDs         []string `uri:"ids,omitempty"`
	PartialName string   `uri:"partialName,omitempty"`
	Name        string   `uri:"name,omitempty"`
}

func dataSourceWorkerPoolsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)
	name := d.Get("name").(string)

	query := workerPoolsDataSourceQuery{
		IDs:         expandArray(d.Get("ids").([]interface{})),
		PartialName: d.Get("partial_name").(string),
		Name:        name,
	}

	// An author who pages gets the page they asked for. An author who does not page
	// gets the whole collection: the server answers a first page of 10 by default,
	// and a data source that stops there silently drops every pool past it. The raw
	// config tells an unset skip or take from one the configuration sets to 0.
	config := d.GetRawConfig()
	skipValue, takeValue := configuredValue(config, "skip"), configuredValue(config, "take")
	skipSet := skipValue.IsKnown() && !skipValue.IsNull()
	takeSet := takeValue.IsKnown() && !takeValue.IsNull()
	fetchWholeCollection := !skipSet && !takeSet
	if fetchWholeCollection {
		query.Take = strconv.Itoa(workerPoolsAllTake)
	} else {
		if skipSet {
			query.Skip = strconv.Itoa(d.Get("skip").(int))
		}
		if takeSet {
			query.Take = strconv.Itoa(d.Get("take").(int))
		}
	}

	pools, err := getWorkerPools(client, d.Get("space_id").(string), query, fetchWholeCollection)
	if err != nil {
		return diag.FromErr(fmt.Errorf("unable to load worker pools: %w", err))
	}

	flattenedWorkerPools := []interface{}{}
	for _, workerPool := range pools {
		// The server answers a case-insensitive exact match on name. The check keeps
		// that meaning on a server that reads the filter differently, and it is the
		// only filter when the server answers the query but not the name.
		if name != "" && !strings.EqualFold(workerPool.Name, name) {
			continue
		}
		flattenedWorkerPools = append(flattenedWorkerPools, flattenWorkerPool(workerPool))
	}

	if err := d.Set("worker_pools", flattenedWorkerPools); err != nil {
		return diag.FromErr(err)
	}
	d.SetId("Worker Pools " + time.Now().UTC().String())

	return nil
}

// getWorkerPools sends the query. The client is the provider's own, so a query
// that names no space reads the space the provider is configured with. The
// whole-collection query follows the page links the server offers, should it ever
// answer fewer pools than its own TotalResults — a cap on the take, say — rather
// than dropping the rest. A query that names a page of its own gets that page and
// no more, links or no links.
func getWorkerPools(client *client.Client, spaceID string, query workerPoolsDataSourceQuery, followPages bool) ([]*workerpools.WorkerPoolResource, error) {
	page, err := newclient.GetByQuery[workerpools.WorkerPoolResource](client, workerPoolsQueryTemplate, spaceID, query)
	if err != nil {
		return nil, err
	}

	found := page.Items
	if !followPages {
		return found, nil
	}

	for page.Links.PageNext != "" && len(found) < page.TotalResults {
		next, err := newclient.Get[resources.Resources[*workerpools.WorkerPoolResource]](client.HttpSession(), page.Links.PageNext)
		if err != nil {
			return nil, err
		}
		if len(next.Items) == 0 {
			// The server offered a next page and then answered none; do not spin on it.
			break
		}
		found = append(found, next.Items...)
		page = next
	}

	return found, nil
}
