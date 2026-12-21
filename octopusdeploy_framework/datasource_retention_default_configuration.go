package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type retentionDefaultConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &retentionDefaultConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &retentionDefaultConfigurationDataSource{}

func NewRetentionDefaultConfigurationDataSource() datasource.DataSource {
	return &retentionDefaultConfigurationDataSource{}
}

func (d *retentionDefaultConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RetentionDefaultConfigurationDataSourceName)
}

func (d *retentionDefaultConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.RetentionDefaultConfigurationSchema{}.GetDatasourceSchema()
}

func (d *retentionDefaultConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one retention default configuration the instance holds, which
// Octopus answers whether or not anything has ever set a default on it, and
// answers with no days for an instance holding none.
func (d *retentionDefaultConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.RetentionDefaultConfigurationDataSourceName, struct{}{})

	configuration, err := getRetentionDefaultConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load retention default configuration", err.Error())
		return
	}

	data := flattenRetentionDefaultConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.RetentionDefaultConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
