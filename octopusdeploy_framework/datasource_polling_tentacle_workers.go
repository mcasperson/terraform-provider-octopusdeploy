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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type pollingTentacleWorkersDataSource struct {
	*Config
}

func NewPollingTentacleWorkersDataSource() datasource.DataSource {
	return &pollingTentacleWorkersDataSource{}
}

func (*pollingTentacleWorkersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PollingTentacleWorkersDataSourceName)
}

func (d *pollingTentacleWorkersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (*pollingTentacleWorkersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PollingTentacleWorkerSchema{}.GetDatasourceSchema()
}

// pollingTentacleWorkersQueryTemplate is the workers collection template, plus the thumbprint
// filter the typed query carries. machines.WorkersQuery holds IsDisabled, Skip and Take as a
// bool and ints whose zero values the query expansion omits, so isDisabled=false and an
// unpaged read can never be sent through it; this query holds them as strings instead.
const pollingTentacleWorkersQueryTemplate = "/api/{spaceId}/workers{/id}{?skip,take,name,ids,partialName,isDisabled,healthStatuses,commStyles,shellNames,thumbprint}"

// pollingTentacleWorkersDataSourceQuery mirrors machines.WorkersQuery, but holds isDisabled,
// skip and take as strings, so an explicitly configured false or 0 reaches the server.
type pollingTentacleWorkersDataSourceQuery struct {
	Skip                string   `uri:"skip,omitempty"`
	Take                string   `uri:"take,omitempty"`
	Name                string   `uri:"name,omitempty"`
	IDs                 []string `uri:"ids,omitempty"`
	PartialName         string   `uri:"partialName,omitempty"`
	IsDisabled          string   `uri:"isDisabled,omitempty"`
	HealthStatuses      []string `uri:"healthStatuses,omitempty"`
	CommunicationStyles []string `uri:"commStyles,omitempty"`
	ShellNames          []string `uri:"shellNames,omitempty"`
	Thumbprint          string   `uri:"thumbprint,omitempty"`
}

func (d *pollingTentacleWorkersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PollingTentacleWorkersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	skipSet := !data.Skip.IsNull() && !data.Skip.IsUnknown()
	takeSet := !data.Take.IsNull() && !data.Take.IsUnknown()
	fetchWholeCollection := !skipSet && !takeSet

	query := pollingTentacleWorkersDataSourceQuery{
		CommunicationStyles: []string{schemas.PollingTentacleCommunicationStyle},
		HealthStatuses:      util.ExpandStringList(data.HealthStatuses),
		IDs:                 util.GetIds(data.IDs),
		IsDisabled:          workersIsDisabledFilter(data.IsDisabled),
		Name:                data.Name.ValueString(),
		PartialName:         data.PartialName.ValueString(),
		ShellNames:          util.ExpandStringList(data.ShellNames),
		Thumbprint:          data.Thumbprint.ValueString(),
	}
	if fetchWholeCollection {
		// The server answers a first page of 30 by default; an unpaged read must ask
		// for the whole collection, as the server's own Page.All link does.
		query.Take = strconv.Itoa(workersAllTake)
	} else {
		if skipSet {
			query.Skip = strconv.FormatInt(data.Skip.ValueInt64(), 10)
		}
		if takeSet {
			query.Take = strconv.FormatInt(data.Take.ValueInt64(), 10)
		}
	}

	util.DatasourceReading(ctx, "polling tentacle workers", query)

	found, err := d.readAllPollingTentacleWorkers(data.SpaceID.ValueString(), query, fetchWholeCollection)
	if err != nil {
		resp.Diagnostics.AddError("unable to load polling tentacle workers", err.Error())
		return
	}

	elements := flattenPollingTentacleWorkers(found)

	util.DatasourceResultCount(ctx, "polling tentacle workers", len(elements))

	list, diags := types.ListValue(types.ObjectType{AttrTypes: schemas.PollingTentacleWorkerObjectType()}, elements)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.PollingTentacleWorkers = list
	data.ID = types.StringValue("PollingTentacleWorkers " + time.Now().UTC().String())

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// readAllPollingTentacleWorkers sends the query. A whole-collection query follows the
// page links the server offers, should it ever answer fewer workers than its own
// TotalResults; a query that names a page of its own gets that page and no more.
func (d *pollingTentacleWorkersDataSource) readAllPollingTentacleWorkers(spaceID string, query pollingTentacleWorkersDataSourceQuery, followPages bool) ([]*machines.Worker, error) {
	page, err := newclient.GetByQuery[machines.Worker](d.Client, pollingTentacleWorkersQueryTemplate, spaceID, query)
	if err != nil {
		return nil, err
	}

	if !followPages {
		return page.Items, nil
	}

	found := page.Items
	for page.Links.PageNext != "" && len(found) < page.TotalResults {
		next, err := newclient.Get[resources.Resources[*machines.Worker]](d.Client.HttpSession(), page.Links.PageNext)
		if err != nil {
			return nil, err
		}
		if len(next.Items) == 0 {
			break
		}
		found = append(found, next.Items...)
		page = next
	}

	return found, nil
}

// flattenPollingTentacleWorkers keeps only polling Tentacle workers. The query already filters by communication
// style; this guards against a server that ignores the filter.
func flattenPollingTentacleWorkers(items []*machines.Worker) []attr.Value {
	elements := make([]attr.Value, 0, len(items))
	for _, worker := range items {
		if element, ok := schemas.FlattenPollingTentacleWorker(worker); ok {
			elements = append(elements, element)
		}
	}
	return elements
}
