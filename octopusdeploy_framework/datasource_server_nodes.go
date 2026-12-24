package octopusdeploy_framework

import (
	"context"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type serverNodesDataSource struct {
	*Config
}

type serverNodesDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	PartialName types.String `tfsdk:"partial_name"`
	ServerNodes types.List   `tfsdk:"server_nodes"`
}

func NewServerNodesDataSource() datasource.DataSource {
	return &serverNodesDataSource{}
}

func (d *serverNodesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ServerNodesDataSourceName)
}

func (d *serverNodesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ServerNodesDataSourceSchema()
}

func (d *serverNodesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *serverNodesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data serverNodesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	nodes, err := listServerNodes(d.Client, util.ExpandStringList(data.IDs), data.PartialName.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load server nodes", err.Error())
		return
	}

	objectType := types.ObjectType{AttrTypes: schemas.ServerNodeObjectType()}
	elements := make([]attr.Value, 0, len(nodes))
	for i := range nodes {
		elements = append(elements, flattenServerNodeForDataSource(&nodes[i]))
	}
	list, diags := types.ListValue(objectType, elements)
	resp.Diagnostics.Append(diags...)
	data.ServerNodes = list
	data.ID = types.StringValue("Server Nodes " + time.Now().UTC().String())
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func flattenServerNodeForDataSource(answered *serverNode) types.Object {
	node := flattenServerNode(answered)
	return util.ObjectValue(schemas.ServerNodeObjectType(), map[string]attr.Value{
		"id":                     node.ID,
		"name":                   node.Name,
		"max_concurrent_tasks":   node.MaxConcurrentTasks,
		"is_in_maintenance_mode": node.IsInMaintenanceMode,
	})
}
