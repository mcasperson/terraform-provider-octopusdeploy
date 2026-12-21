package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type telemetryConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &telemetryConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &telemetryConfigurationDataSource{}

func NewTelemetryConfigurationDataSource() datasource.DataSource {
	return &telemetryConfigurationDataSource{}
}

func (d *telemetryConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.TelemetryConfigurationDataSourceName)
}

func (d *telemetryConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.TelemetryConfigurationSchema{}.GetDatasourceSchema()
}

func (d *telemetryConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one telemetry configuration the instance holds, which Octopus
// answers with the reporting it was installed to do whether or not anything has
// ever written to it.
func (d *telemetryConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.TelemetryConfigurationDataSourceName, struct{}{})

	configuration, err := getTelemetryConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load telemetry configuration", err.Error())
		return
	}

	data := flattenTelemetryConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.TelemetryConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
