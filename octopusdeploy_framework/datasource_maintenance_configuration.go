package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type maintenanceConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &maintenanceConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &maintenanceConfigurationDataSource{}

func NewMaintenanceConfigurationDataSource() datasource.DataSource {
	return &maintenanceConfigurationDataSource{}
}

func (d *maintenanceConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.MaintenanceConfigurationDataSourceName)
}

func (d *maintenanceConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.MaintenanceConfigurationSchema{}.GetDatasourceSchema()
}

func (d *maintenanceConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one maintenance configuration the instance holds, however it
// came by it, which is the mode an instance is installed holding - not in
// maintenance mode - until something writes another one.
func (d *maintenanceConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.MaintenanceConfigurationDataSourceName, struct{}{})

	configuration, err := getMaintenanceConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load maintenance configuration", err.Error())
		return
	}

	data := flattenMaintenanceConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.MaintenanceConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
