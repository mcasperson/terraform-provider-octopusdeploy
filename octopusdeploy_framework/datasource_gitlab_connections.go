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
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gitLabConnectionsDataSource struct {
	*Config
}

var _ datasource.DataSource = &gitLabConnectionsDataSource{}
var _ datasource.DataSourceWithConfigure = &gitLabConnectionsDataSource{}

func NewGitLabConnectionsDataSource() datasource.DataSource {
	return &gitLabConnectionsDataSource{}
}

func (d *gitLabConnectionsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitLabConnectionDataSourceName)
}

func (d *gitLabConnectionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.GitLabConnectionSchema{}.GetDatasourceSchema()
}

func (d *gitLabConnectionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *gitLabConnectionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.GitLabConnectionsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter := gitLabConnectionFilter{
		IDs:         util.GetIds(data.IDs),
		PartialName: data.PartialName.ValueString(),
		SpaceID:     data.SpaceID.ValueString(),
		Skip:        data.Skip.ValueInt64(),
		Take:        data.Take.ValueInt64(),
	}
	util.DatasourceReading(ctx, schemas.GitLabConnectionDataSourceName, filter)

	resp.Diagnostics.Append(d.Config.EnsureResourceCompatibilityByFeature(util.GetTypeName(schemas.GitLabConnectionDataSourceName), schemas.GitLabIntegrationFeatureToggle)...)
	if resp.Diagnostics.HasError() {
		return
	}

	found, err := listGitLabConnections(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load GitLab connections", err.Error())
		return
	}

	elementType := types.ObjectType{AttrTypes: schemas.GitLabConnectionObjectType()}
	matching := filter.apply(found)
	values := make([]attr.Value, 0, len(matching))
	for _, connection := range matching {
		value, diags := flattenGitLabConnectionForDataSource(connection)
		resp.Diagnostics.Append(diags...)
		values = append(values, value)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	list, diags := types.ListValue(elementType, values)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue("GitLab Connections " + time.Now().UTC().String())
	data.Connections = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// gitLabConnectionFilter holds the data source's filters. The collection
// endpoint takes only paging, so every filter and the paging are applied to the
// full result.
type gitLabConnectionFilter struct {
	IDs         []string
	PartialName string
	SpaceID     string
	Skip        int64
	Take        int64
}

func (f gitLabConnectionFilter) apply(found []*gitLabConnection) []*gitLabConnection {
	filtered := make([]*gitLabConnection, 0, len(found))
	for _, connection := range found {
		if connection == nil {
			continue
		}
		if len(f.IDs) > 0 && !slices.ContainsFunc(f.IDs, func(id string) bool { return strings.EqualFold(id, connection.ID) }) {
			continue
		}
		if strings.TrimSpace(f.PartialName) != "" && !strings.Contains(strings.ToLower(connection.DisplayName), strings.ToLower(f.PartialName)) {
			continue
		}
		if strings.TrimSpace(f.SpaceID) != "" && !gitLabConnectionAvailableToSpace(connection, f.SpaceID) {
			continue
		}
		filtered = append(filtered, connection)
	}

	if f.Skip >= int64(len(filtered)) {
		return []*gitLabConnection{}
	}
	if f.Skip > 0 {
		filtered = filtered[f.Skip:]
	}
	if f.Take > 0 && f.Take < int64(len(filtered)) {
		filtered = filtered[:f.Take]
	}
	return filtered
}

// gitLabConnectionAvailableToSpace mirrors GitLabConnection.IsAvailableToSpace, which a
// disabled connection fails: Octopus makes a disabled connection available to nothing, so the
// data source's space filter must not report one as usable by the given space.
func gitLabConnectionAvailableToSpace(connection *gitLabConnection, spaceID string) bool {
	if !connection.IsEnabled {
		return false
	}
	if connection.Scope == nil {
		return false
	}
	if connection.Scope.AvailableToAllSpaces {
		return true
	}
	return slices.ContainsFunc(connection.Scope.AvailableToSpaceIDs, func(id string) bool { return strings.EqualFold(id, spaceID) })
}
