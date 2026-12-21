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

type featureFlagsDataSource struct {
	*Config
}

var _ datasource.DataSource = &featureFlagsDataSource{}
var _ datasource.DataSourceWithConfigure = &featureFlagsDataSource{}

func NewFeatureFlagsDataSource() datasource.DataSource {
	return &featureFlagsDataSource{}
}

func (d *featureFlagsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.FeatureFlagDataSourceName)
}

func (d *featureFlagsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.FeatureFlagSchema{}.GetDatasourceSchema()
}

func (d *featureFlagsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *featureFlagsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.FeatureFlagsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.FeatureFlagDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveFeatureFlagSpaceID(d.Client, data.SpaceID)
	projectID := data.ProjectID.ValueString()

	found, err := listFeatureFlagSummaries(d.Client, spaceID, projectID, partialName)
	if err != nil {
		resp.Diagnostics.AddError("unable to load feature flags", err.Error())
		return
	}

	matched := filterFeatureFlagSummaries(found, ids, name, partialName)
	matched = pageFeatureFlagSummaries(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.FeatureFlagDataSourceName, len(matched))

	// The collection endpoint answers with a summary whose phases carry no
	// rules, so the flags that survive filtering and paging are read
	// individually to give the data source the same shape as the resource.
	flattenedFlags := []interface{}{}
	for _, summary := range matched {
		flag, err := getFeatureFlag(d.Client, spaceID, projectID, summary.ID)
		if err != nil {
			resp.Diagnostics.AddError("unable to load feature flag", err.Error())
			return
		}

		value, diags := flattenFeatureFlagForDataSource(flag)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedFlags = append(flattenedFlags, value)
	}

	data.ID = types.StringValue("Feature Flags " + time.Now().UTC().String())
	data.FeatureFlags, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.FeatureFlagObjectType()}, flattenedFlags)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterFeatureFlagSummaries narrows a result set to the requested ids, exact
// name and partial name.
//
// The collection endpoint is templated {?skip,take,partialName,tags,
// environments,rolloutGroups}: it has no ids filter and no exact name filter,
// so those two filters are applied here. The name filter is an exact match,
// which is what distinguishes it from the case-insensitive partial name match.
func filterFeatureFlagSummaries(found []*featureFlagSummary, ids []string, name string, partialName string) []*featureFlagSummary {
	filtered := make([]*featureFlagSummary, 0, len(found))

	for _, flag := range found {
		if len(ids) > 0 && !slices.Contains(ids, flag.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && flag.Name != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(flag.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, flag)
	}

	return filtered
}

// pageFeatureFlagSummaries applies skip and take to a result set that was
// filtered locally, matching the way the server applies them after its own
// filters.
func pageFeatureFlagSummaries(found []*featureFlagSummary, skip int64, take int64) []*featureFlagSummary {
	if skip >= int64(len(found)) {
		return []*featureFlagSummary{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
