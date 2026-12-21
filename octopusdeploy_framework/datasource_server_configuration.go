package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type serverConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &serverConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &serverConfigurationDataSource{}

func NewServerConfigurationDataSource() datasource.DataSource {
	return &serverConfigurationDataSource{}
}

func (d *serverConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ServerConfigurationDataSourceName)
}

func (d *serverConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ServerConfigurationSchema{}.GetDatasourceSchema()
}

func (d *serverConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one server configuration the instance holds, which Octopus
// answers whether or not anything has ever named a URI on it, and answers with an
// empty URI for an instance holding none.
func (d *serverConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.ServerConfigurationDataSourceName, struct{}{})

	configuration, err := getServerConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load server configuration", err.Error())
		return
	}

	data := flattenServerConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.ServerConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
