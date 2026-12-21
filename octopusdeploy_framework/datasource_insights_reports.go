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

type insightsReportsDataSource struct {
	*Config
}

var _ datasource.DataSource = &insightsReportsDataSource{}
var _ datasource.DataSourceWithConfigure = &insightsReportsDataSource{}

func NewInsightsReportsDataSource() datasource.DataSource {
	return &insightsReportsDataSource{}
}

func (d *insightsReportsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.InsightsReportDataSourceName)
}

func (d *insightsReportsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.InsightsReportSchema{}.GetDatasourceSchema()
}

func (d *insightsReportsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *insightsReportsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.InsightsReportsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.InsightsReportDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
	}{ids, name, partialName})

	spaceID := resolveInsightsReportSpaceID(d.Client, data.SpaceID)

	found, err := listInsightsReports(d.Client, spaceID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load insights reports", err.Error())
		return
	}

	matched := filterInsightsReports(found, ids, name, partialName)
	matched = pageInsightsReports(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.InsightsReportDataSourceName, len(matched))

	flattenedReports := []interface{}{}
	for _, report := range matched {
		value, diags := flattenInsightsReportForDataSource(ctx, report)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedReports = append(flattenedReports, value)
	}

	data.ID = types.StringValue("Insights Reports " + time.Now().UTC().String())
	data.InsightsReports, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.InsightsReportObjectType()}, flattenedReports)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterInsightsReports narrows a result set to the requested ids, exact name
// and partial name.
//
// The collection endpoint has no filter parameters at all - its link template is
// {?skip,take} - so every filter the data source exposes is applied here. The
// name filter is an exact match, which is what distinguishes it from the
// case-insensitive partial name match.
func filterInsightsReports(found []*insightsReport, ids []string, name string, partialName string) []*insightsReport {
	filtered := make([]*insightsReport, 0, len(found))

	for _, report := range found {
		if len(ids) > 0 && !slices.Contains(ids, report.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && report.Name != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(report.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, report)
	}

	return filtered
}

// pageInsightsReports applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageInsightsReports(found []*insightsReport, skip int64, take int64) []*insightsReport {
	if skip >= int64(len(found)) {
		return []*insightsReport{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
