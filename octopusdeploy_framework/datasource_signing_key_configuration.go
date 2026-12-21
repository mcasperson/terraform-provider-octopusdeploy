package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type signingKeyConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &signingKeyConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &signingKeyConfigurationDataSource{}

func NewSigningKeyConfigurationDataSource() datasource.DataSource {
	return &signingKeyConfigurationDataSource{}
}

func (d *signingKeyConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SigningKeyConfigurationDataSourceName)
}

func (d *signingKeyConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.SigningKeyConfigurationSchema{}.GetDatasourceSchema()
}

func (d *signingKeyConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one signing key configuration the instance holds, which
// Octopus answers with the rotation policy it installed it with whether or not a
// signing key has ever been rotated on it.
func (d *signingKeyConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.SigningKeyConfigurationDataSourceName, struct{}{})

	configuration, err := getSigningKeyConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load signing key configuration", err.Error())
		return
	}

	data := flattenSigningKeyConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.SigningKeyConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
