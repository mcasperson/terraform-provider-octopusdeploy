package octopusdeploy_framework

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- octopusdeploy_github_connections -------------------------------------------------

type gitHubConnectionsDataSource struct {
	*Config
}

var _ datasource.DataSource = &gitHubConnectionsDataSource{}
var _ datasource.DataSourceWithConfigure = &gitHubConnectionsDataSource{}

func NewGitHubConnectionsDataSource() datasource.DataSource {
	return &gitHubConnectionsDataSource{}
}

func (d *gitHubConnectionsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitHubConnectionDataSourceName)
}

func (d *gitHubConnectionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.GitHubConnectionSchema{}.GetDatasourceSchema()
}

func (d *gitHubConnectionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *gitHubConnectionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.GitHubConnectionsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := data.SpaceID.ValueString()
	if spaceID == "" {
		spaceID = d.Client.GetSpaceID()
	}
	filter := gitHubConnectionFilter{IDs: util.GetIds(data.IDs), Skip: data.Skip.ValueInt64(), Take: data.Take.ValueInt64()}
	util.DatasourceReading(ctx, schemas.GitHubConnectionDataSourceName, filter)

	list, diags := readGitHubConnectionList(d.Config, spaceGitHubConnectionAPI(spaceID), filter)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue("GitHub Connections " + time.Now().UTC().String())
	data.Connections = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ---- octopusdeploy_platform_hub_github_connections ------------------------------------

type platformHubGitHubConnectionsDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubGitHubConnectionsDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubGitHubConnectionsDataSource{}

func NewPlatformHubGitHubConnectionsDataSource() datasource.DataSource {
	return &platformHubGitHubConnectionsDataSource{}
}

func (d *platformHubGitHubConnectionsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubGitHubConnectionDataSourceName)
}

func (d *platformHubGitHubConnectionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubGitHubConnectionSchema{}.GetDatasourceSchema()
}

func (d *platformHubGitHubConnectionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *platformHubGitHubConnectionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PlatformHubGitHubConnectionsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter := gitHubConnectionFilter{IDs: util.GetIds(data.IDs), Skip: data.Skip.ValueInt64(), Take: data.Take.ValueInt64()}
	util.DatasourceReading(ctx, schemas.PlatformHubGitHubConnectionDataSourceName, filter)

	list, diags := readGitHubConnectionList(d.Config, platformHubGitHubConnectionAPI(), filter)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue("Platform Hub GitHub Connections " + time.Now().UTC().String())
	data.Connections = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ---- shared -------------------------------------------------------------------------

// gitHubConnectionFilter holds a data source's filters. The list endpoints take
// only paging, so the filters and the paging are applied to the full result.
type gitHubConnectionFilter struct {
	IDs  []string
	Skip int64
	Take int64
}

func (f gitHubConnectionFilter) apply(found []*gitHubConnectionSummary) []*gitHubConnectionSummary {
	filtered := make([]*gitHubConnectionSummary, 0, len(found))
	for _, connection := range found {
		if connection == nil {
			continue
		}
		if len(f.IDs) > 0 && !slices.ContainsFunc(f.IDs, func(id string) bool { return strings.EqualFold(id, connection.ID) }) {
			continue
		}
		filtered = append(filtered, connection)
	}

	if f.Skip >= int64(len(filtered)) {
		return []*gitHubConnectionSummary{}
	}
	if f.Skip > 0 {
		filtered = filtered[f.Skip:]
	}
	if f.Take > 0 && f.Take < int64(len(filtered)) {
		filtered = filtered[:f.Take]
	}
	return filtered
}

// readGitHubConnectionList answers an empty list, rather than an error, when
// the server cannot use the GitHub App: its list endpoints answer 404 then, and
// such a server has no connections to list.
func readGitHubConnectionList(config *Config, api gitHubConnectionAPI, filter gitHubConnectionFilter) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	elementType := types.ObjectType{AttrTypes: schemas.GitHubConnectionObjectType()}

	found, err := listGitHubConnections(config.Client, api)
	if err != nil && !isAPINotFound(err) {
		diags.AddError("unable to load "+api.description+"s", err.Error())
		return types.ListNull(elementType), diags
	}

	matching := filter.apply(found)
	values := make([]attr.Value, 0, len(matching))
	for _, connection := range matching {
		value, valueDiags := flattenGitHubConnectionSummary(connection)
		diags.Append(valueDiags...)
		values = append(values, value)
	}
	if diags.HasError() {
		return types.ListNull(elementType), diags
	}

	list, listDiags := types.ListValue(elementType, values)
	diags.Append(listDiags...)
	return list, diags
}
