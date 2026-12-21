package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type openTelemetryTraceFileExportConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &openTelemetryTraceFileExportConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &openTelemetryTraceFileExportConfigurationDataSource{}

func NewOpenTelemetryTraceFileExportConfigurationDataSource() datasource.DataSource {
	return &openTelemetryTraceFileExportConfigurationDataSource{}
}

func (d *openTelemetryTraceFileExportConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.OpenTelemetryTraceFileExportConfigurationDataSourceName)
}

func (d *openTelemetryTraceFileExportConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.OpenTelemetryTraceFileExportConfigurationSchema{}.GetDatasourceSchema()
}

func (d *openTelemetryTraceFileExportConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one trace file export configuration the instance holds, which
// Octopus answers with the export it was installed to do - traces written
// nowhere, a budget of 500 MB and no age limit - whether or not anything has ever
// written to it.
func (d *openTelemetryTraceFileExportConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.OpenTelemetryTraceFileExportConfigurationDataSourceName, struct{}{})

	configuration, err := getOpenTelemetryTraceFileExportConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load OpenTelemetry trace file export configuration", err.Error())
		return
	}

	data := flattenOpenTelemetryTraceFileExportConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.OpenTelemetryTraceFileExportConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
