package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type platformHubVersionControlSettingsDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubVersionControlSettingsDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubVersionControlSettingsDataSource{}

func NewPlatformHubVersionControlSettingsDataSource() datasource.DataSource {
	return &platformHubVersionControlSettingsDataSource{}
}

func (d *platformHubVersionControlSettingsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubVersionControlSettingsDataSourceName)
}

func (d *platformHubVersionControlSettingsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubVersionControlSettingsDataSourceSchema{}.GetDatasourceSchema()
}

func (d *platformHubVersionControlSettingsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the single Platform Hub version control configuration, whichever credential type it
// uses. An unconfigured Platform Hub is answered with an empty URL rather than an error.
func (d *platformHubVersionControlSettingsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.PlatformHubVersionControlSettingsDataSourceName, struct{}{})

	settings, err := getPlatformHubVersionControlSettings(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load platform hub version control settings", err.Error())
		return
	}

	data := flattenPlatformHubVersionControlSettingsDataSource(settings)

	util.DatasourceResultCount(ctx, schemas.PlatformHubVersionControlSettingsDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
