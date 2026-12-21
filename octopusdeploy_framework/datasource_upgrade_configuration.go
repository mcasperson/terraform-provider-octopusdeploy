package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type upgradeConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &upgradeConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &upgradeConfigurationDataSource{}

func NewUpgradeConfigurationDataSource() datasource.DataSource {
	return &upgradeConfigurationDataSource{}
}

func (d *upgradeConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.UpgradeConfigurationDataSourceName)
}

func (d *upgradeConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.UpgradeConfigurationSchema{}.GetDatasourceSchema()
}

func (d *upgradeConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one upgrade configuration the instance holds, which Octopus
// answers with the policy it installed it with whether or not the instance has
// ever asked for a newer version of itself.
func (d *upgradeConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.UpgradeConfigurationDataSourceName, struct{}{})

	configuration, err := getUpgradeConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load upgrade configuration", err.Error())
		return
	}

	data := flattenUpgradeConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.UpgradeConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
