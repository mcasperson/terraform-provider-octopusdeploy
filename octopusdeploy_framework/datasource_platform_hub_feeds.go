package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubFeedsDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubFeedsDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubFeedsDataSource{}

func NewPlatformHubFeedsDataSource() datasource.DataSource {
	return &platformHubFeedsDataSource{}
}

func (d *platformHubFeedsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubFeedDataSourceName)
}

func (d *platformHubFeedsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubFeedSchema{}.GetDatasourceSchema()
}

func (d *platformHubFeedsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *platformHubFeedsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PlatformHubFeedsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	feedTypes := util.ExpandStringList(data.FeedTypes)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.PlatformHubFeedDataSourceName, struct {
		IDs         []string
		FeedTypes   []string
		Name        string
		PartialName string
	}{ids, feedTypes, name, partialName})

	found, err := listPlatformHubFeeds(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load Platform Hub feeds", err.Error())
		return
	}

	matched := filterPlatformHubFeeds(found, ids, feedTypes, name, partialName)
	matched = pagePlatformHubFeeds(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.PlatformHubFeedDataSourceName, len(matched))

	flattenedFeeds := []interface{}{}
	for _, feed := range matched {
		value, diags := flattenPlatformHubFeedForDataSource(feed)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedFeeds = append(flattenedFeeds, value)
	}

	data.ID = types.StringValue("Platform Hub Feeds " + time.Now().UTC().String())
	data.PlatformHubFeeds, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.PlatformHubFeedObjectType()}, flattenedFeeds)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPlatformHubFeeds reads the feeds of the instance.
//
// More than a page is asked for because the endpoint takes its ids and feed type
// filters as repeated query parameters rather than as the lists the data source
// is given, and its name filter matches without regard to case. The whole result
// set is read so that the filters can be applied uniformly:
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/platformhub/feeds?take=2147483647" | jq -c '{TotalResults, names: [.Items[].Name]}'
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/platformhub/feeds?ids=Feeds-1&ids=Feeds-2" | jq -c '{TotalResults}'
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/platformhub/feeds?feedType=Docker&feedType=NuGet" | jq -c '{TotalResults}'
func listPlatformHubFeeds(client newclient.Client) ([]*platformHubFeed, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", platformHubFeedsPath(), math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*platformHubFeed]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// filterPlatformHubFeeds narrows a result set to the requested ids, feed types,
// exact name and partial name.
//
// The name is matched whole, which is what distinguishes it from the partial name
// the endpoint answers with, where a partial name matches any part of a name.
// Octopus takes a name case insensitively, and a feed type is matched as it is
// written because Octopus reports the type of every feed it holds.
func filterPlatformHubFeeds(found []*platformHubFeed, ids []string, feedTypes []string, name string, partialName string) []*platformHubFeed {
	filtered := make([]*platformHubFeed, 0, len(found))

	for _, feed := range found {
		if len(ids) > 0 && !slices.Contains(ids, feed.ID) {
			continue
		}

		if len(feedTypes) > 0 && !slices.Contains(feedTypes, feed.FeedType) {
			continue
		}

		if strings.TrimSpace(name) != "" && !strings.EqualFold(feed.Name, name) {
			continue
		}

		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(feed.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, feed)
	}

	return filtered
}

// pagePlatformHubFeeds applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pagePlatformHubFeeds(found []*platformHubFeed, skip int64, take int64) []*platformHubFeed {
	if skip >= int64(len(found)) {
		return []*platformHubFeed{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
