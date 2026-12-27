package octopusdeploy_framework

import (
	"context"
	"strconv"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type workersDataSource struct {
	*Config
}

func NewWorkersDataSource() datasource.DataSource {
	return &workersDataSource{}
}

func (*workersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("workers")
}

func (e *workersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	e.Config = DataSourceConfiguration(req, resp)
}

func (*workersDataSource) Schema(_ context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.WorkersSchema{}.GetDatasourceSchema()
}

// workersQueryTemplate is the collection template of the workers package of go-octopusdeploy.
// That package does not export its template, and its WorkersQuery holds IsDisabled, Skip and Take
// as a bool and ints, whose zero values the query expansion omits: an isDisabled=false — which
// Octopus reads as "the enabled workers only" — can never be sent through it. The data source
// queries the template itself.
const workersQueryTemplate = "/api/{spaceId}/workers{/id}{?skip,take,name,ids,partialName,isDisabled,healthStatuses,commStyles,shellNames}"

// workersAllTake is the take of the server's own Page.All link. It asks for the whole collection
// in a single answer.
const workersAllTake = 2147483647

// workersDataSourceQuery mirrors machines.WorkersQuery, but holds isDisabled, skip and take as
// strings, so an explicitly configured false or 0 reaches the server: the typed query drops every
// zero value, and Octopus reads a missing isDisabled as no filter at all rather than as "enabled".
type workersDataSourceQuery struct {
	Skip                string   `uri:"skip,omitempty"`
	Take                string   `uri:"take,omitempty"`
	Name                string   `uri:"name,omitempty"`
	IDs                 []string `uri:"ids,omitempty"`
	PartialName         string   `uri:"partialName,omitempty"`
	IsDisabled          string   `uri:"isDisabled,omitempty"`
	HealthStatuses      []string `uri:"healthStatuses,omitempty"`
	CommunicationStyles []string `uri:"commStyles,omitempty"`
}

func (e *workersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.WorkersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	query := workersDataSourceQuery{
		Name:                data.Name.ValueString(),
		IDs:                 util.GetIds(data.IDs),
		PartialName:         data.PartialName.ValueString(),
		CommunicationStyles: util.ExpandStringList(data.CommunicationStyle),
		HealthStatuses:      util.ExpandStringList(data.HealthStatuses),
		IsDisabled:          workersIsDisabledFilter(data.IsDisabled),
	}
	// An author who pages gets the page they asked for. An author who does not page gets the
	// whole collection: the server answers a first page of 30 by default, and a data source
	// that stops there silently drops every worker past it.
	skipSet := !data.Skip.IsNull() && !data.Skip.IsUnknown()
	takeSet := !data.Take.IsNull() && !data.Take.IsUnknown()
	fetchWholeCollection := !skipSet && !takeSet
	if fetchWholeCollection {
		query.Take = strconv.Itoa(workersAllTake)
	} else if skipSet {
		query.Skip = strconv.FormatInt(data.Skip.ValueInt64(), 10)
	}
	if takeSet {
		query.Take = strconv.FormatInt(data.Take.ValueInt64(), 10)
	}

	util.DatasourceReading(ctx, "workers", query)

	foundWorkers, err := e.readAllWorkers(data.SpaceID.ValueString(), query, fetchWholeCollection)
	if err != nil {
		resp.Diagnostics.AddError("unable to load workers", err.Error())
		return
	}

	util.DatasourceResultCount(ctx, "workers", len(foundWorkers))

	workers := []interface{}{}
	for _, worker := range foundWorkers {
		workers = append(workers, schemas.FlattenWorker(worker))
	}

	data.Workers, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.WorkerObjectType()}, workers)
	data.ID = types.StringValue("Workers " + time.Now().UTC().String())

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// readAllWorkers sends the query. The whole-collection query follows the page links the server
// offers, should it ever answer fewer workers than its own TotalResults — a cap on the take, say
// — rather than dropping the rest. A query that names a page of its own gets that page and no
// more, links or no links.
func (e *workersDataSource) readAllWorkers(spaceID string, query workersDataSourceQuery, followPages bool) ([]*machines.Worker, error) {
	page, err := newclient.GetByQuery[machines.Worker](e.Client, workersQueryTemplate, spaceID, query)
	if err != nil {
		return nil, err
	}

	if !followPages {
		return page.Items, nil
	}

	found := page.Items
	for page.Links.PageNext != "" && len(found) < page.TotalResults {
		next, err := newclient.Get[resources.Resources[*machines.Worker]](e.Client.HttpSession(), page.Links.PageNext)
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

// workersIsDisabledFilter answers the filter as a string, because the query expansion omits an
// empty one: "" leaves the state unfiltered, "false" asks for the enabled workers and "true" for
// the disabled ones. Octopus reads a missing isDisabled as no filter, so the bool of the typed
// query could never express "false".
func workersIsDisabledFilter(value types.Bool) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	if value.ValueBool() {
		return "true"
	}
	return "false"
}