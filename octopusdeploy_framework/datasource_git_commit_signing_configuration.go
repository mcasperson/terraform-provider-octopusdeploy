package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

type gitCommitSigningConfigurationDataSource struct {
	*Config
}

var _ datasource.DataSource = &gitCommitSigningConfigurationDataSource{}
var _ datasource.DataSourceWithConfigure = &gitCommitSigningConfigurationDataSource{}

func NewGitCommitSigningConfigurationDataSource() datasource.DataSource {
	return &gitCommitSigningConfigurationDataSource{}
}

func (d *gitCommitSigningConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitCommitSigningConfigurationDataSourceName)
}

func (d *gitCommitSigningConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.GitCommitSigningConfigurationSchema{}.GetDatasourceSchema()
}

func (d *gitCommitSigningConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read reports the one git commit signing configuration the instance holds.
// Octopus answers with it whether or not a key has ever been written to it, so
// what is reported of a key is what Octopus read from the key it holds, however
// that key got there.
func (d *gitCommitSigningConfigurationDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	util.DatasourceReading(ctx, schemas.GitCommitSigningConfigurationDataSourceName, struct{}{})

	configuration, err := getGitCommitSigningConfiguration(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load git commit signing configuration", err.Error())
		return
	}

	data := flattenGitCommitSigningConfigurationDataSource(configuration)

	util.DatasourceResultCount(ctx, schemas.GitCommitSigningConfigurationDataSourceName, 1)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
