package octopusdeploy_framework

import (
	"context"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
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

func (d *pollingTentacleWorkersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PollingTentacleWorkersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	query := pollingTentacleWorkersQuery(data)

	util.DatasourceReading(ctx, "polling tentacle workers", query)

	existingWorkers, err := workers.Get(d.Client, data.SpaceID.ValueString(), query)
	if err != nil {
		resp.Diagnostics.AddError("unable to load polling tentacle workers", err.Error())
		return
	}

	elements := flattenPollingTentacleWorkers(existingWorkers.Items)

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

// pollingTentacleWorkersQuery always pins the communication style to polling Tentacles, whatever else is filtered.
func pollingTentacleWorkersQuery(data schemas.PollingTentacleWorkersDataSourceModel) machines.WorkersQuery {
	return machines.WorkersQuery{
		CommunicationStyles: []string{schemas.PollingTentacleCommunicationStyle},
		HealthStatuses:      util.ExpandStringList(data.HealthStatuses),
		IDs:                 util.GetIds(data.IDs),
		IsDisabled:          data.IsDisabled.ValueBool(),
		Name:                data.Name.ValueString(),
		PartialName:         data.PartialName.ValueString(),
		ShellNames:          util.ExpandStringList(data.ShellNames),
		Skip:                util.GetNumber(data.Skip),
		Take:                util.GetNumber(data.Take),
		Thumbprint:          data.Thumbprint.ValueString(),
	}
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
