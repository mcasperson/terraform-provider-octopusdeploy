package octopusdeploy_framework

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type rolloutGroupsDataSource struct {
	*Config
}

var _ datasource.DataSource = &rolloutGroupsDataSource{}
var _ datasource.DataSourceWithConfigure = &rolloutGroupsDataSource{}

func NewRolloutGroupsDataSource() datasource.DataSource {
	return &rolloutGroupsDataSource{}
}

func (d *rolloutGroupsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RolloutGroupDataSourceName)
}

func (d *rolloutGroupsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.RolloutGroupSchema{}.GetDatasourceSchema()
}

func (d *rolloutGroupsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *rolloutGroupsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.RolloutGroupsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.RolloutGroupDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveRolloutGroupSpaceID(d.Client, data.SpaceID)

	found, err := listRolloutGroups(d.Client, spaceID, data.ProjectID.ValueString(), partialName)
	if err != nil {
		resp.Diagnostics.AddError("unable to load rollout groups", err.Error())
		return
	}

	matched := filterRolloutGroups(found, ids, name, partialName)
	matched = pageRolloutGroups(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.RolloutGroupDataSourceName, len(matched))

	flattenedGroups := []interface{}{}
	for _, group := range matched {
		value, diags := flattenRolloutGroupForDataSource(group)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedGroups = append(flattenedGroups, value)
	}

	data.ID = types.StringValue("Rollout Groups " + time.Now().UTC().String())
	data.RolloutGroups, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.RolloutGroupObjectType()}, flattenedGroups)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterRolloutGroups narrows a result set to the requested ids, exact name and
// partial name.
//
// The collection endpoint is templated {?skip,take,partialName}: it has no ids
// filter and no exact name filter, so those two filters are applied here. The
// name filter matches the whole name, which is what distinguishes it from the
// case-insensitive partial name match, and it ignores case because that is how
// Octopus enforces uniqueness within a project.
func filterRolloutGroups(found []*rolloutGroup, ids []string, name string, partialName string) []*rolloutGroup {
	filtered := make([]*rolloutGroup, 0, len(found))

	for _, group := range found {
		if len(ids) > 0 && !slices.Contains(ids, group.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && !strings.EqualFold(group.Name, name) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(group.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, group)
	}

	return filtered
}

// pageRolloutGroups applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageRolloutGroups(found []*rolloutGroup, skip int64, take int64) []*rolloutGroup {
	if skip >= int64(len(found)) {
		return []*rolloutGroup{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
