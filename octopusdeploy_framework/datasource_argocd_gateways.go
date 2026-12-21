package octopusdeploy_framework

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type argoCDGatewaysDataSource struct {
	*Config
}

var _ datasource.DataSource = &argoCDGatewaysDataSource{}
var _ datasource.DataSourceWithConfigure = &argoCDGatewaysDataSource{}

func NewArgoCDGatewaysDataSource() datasource.DataSource {
	return &argoCDGatewaysDataSource{}
}

func (d *argoCDGatewaysDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ArgoCDGatewayDataSourceName)
}

func (d *argoCDGatewaysDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ArgoCDGatewaySchema{}.GetDatasourceSchema()
}

func (d *argoCDGatewaysDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *argoCDGatewaysDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.ArgoCDGatewaysDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	environmentIDs := util.GetIds(data.EnvironmentIDs)
	healthStatuses := util.GetIds(data.HealthStatuses)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.ArgoCDGatewayDataSourceName, struct {
		IDs            []string
		EnvironmentIDs []string
		HealthStatuses []string
		Name           string
		PartialName    string
	}{ids, environmentIDs, healthStatuses, name, partialName})

	spaceID := resolveArgoCDGatewaySpaceID(d.Client, data.SpaceID)

	summaries, err := listArgoCDGatewaySummaries(d.Client, spaceID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load Argo CD gateways", err.Error())
		return
	}

	matched := filterArgoCDGatewaySummaries(summaries, ids, environmentIDs, healthStatuses, name, partialName)
	matched = pageArgoCDGatewaySummaries(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.ArgoCDGatewayDataSourceName, len(matched))

	flattenedGateways := []interface{}{}
	for _, summary := range matched {
		// The list endpoint answers with a summary that omits the client ID, the
		// install details and the health check bookkeeping, so each gateway is
		// read to report them. A gateway deleted while this is happening is
		// reported from its summary alone.
		gateway, err := getArgoCDGateway(d.Client, spaceID, summary.ID)
		if err != nil {
			if apiError, ok := err.(*core.APIError); !ok || apiError.StatusCode != http.StatusNotFound {
				resp.Diagnostics.AddError("unable to load Argo CD gateway", err.Error())
				return
			}
		}

		value := flattenArgoCDGatewayForDataSource(summary, gateway, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedGateways = append(flattenedGateways, value)
	}

	data.ID = types.StringValue("Argo CD Gateways " + time.Now().UTC().String())
	data.ArgoCDGateways, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.ArgoCDGatewayObjectType()}, flattenedGateways)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterArgoCDGatewaySummaries narrows a result set to the requested ids, exact
// name, partial name, environments and health statuses.
//
// The list endpoint has no ids filter and applies its name filter as a
// case-sensitive comparison, so every filter is applied here instead; the name
// filter matches the whole name, which is what distinguishes it from the partial
// name, and both comparisons ignore case because that is how Octopus matches
// names elsewhere.
func filterArgoCDGatewaySummaries(found []*argoCDGatewaySummary, ids []string, environmentIDs []string, healthStatuses []string, name string, partialName string) []*argoCDGatewaySummary {
	filtered := make([]*argoCDGatewaySummary, 0, len(found))

	for _, summary := range found {
		if len(ids) > 0 && !slices.Contains(ids, summary.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && !strings.EqualFold(summary.Name, name) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(summary.Name), strings.ToLower(partialName)) {
			continue
		}
		if len(environmentIDs) > 0 && !anyArgoCDGatewayEnvironment(summary, environmentIDs) {
			continue
		}
		if len(healthStatuses) > 0 && !slices.ContainsFunc(healthStatuses, func(healthStatus string) bool {
			return strings.EqualFold(healthStatus, summary.HealthStatus)
		}) {
			continue
		}

		filtered = append(filtered, summary)
	}

	return filtered
}

// anyArgoCDGatewayEnvironment answers whether a gateway is scoped to any of the
// requested environments.
func anyArgoCDGatewayEnvironment(summary *argoCDGatewaySummary, environmentIDs []string) bool {
	return slices.ContainsFunc(environmentIDs, func(environmentID string) bool {
		return slices.Contains(summary.EnvironmentIDs, environmentID)
	})
}

// pageArgoCDGatewaySummaries applies skip and take to a result set that was
// filtered locally. The endpoint reports its count before it applies its own
// filters, so paging cannot be delegated to it.
func pageArgoCDGatewaySummaries(found []*argoCDGatewaySummary, skip int64, take int64) []*argoCDGatewaySummary {
	if skip >= int64(len(found)) {
		return []*argoCDGatewaySummary{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
