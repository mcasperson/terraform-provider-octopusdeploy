package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type dashboardConfigurationDataSource struct {
	*Config
}

func NewDashboardConfigurationDataSource() datasource.DataSource {
	return &dashboardConfigurationDataSource{}
}

func (d *dashboardConfigurationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.DashboardConfigurationDataSourceName)
}

func (d *dashboardConfigurationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *dashboardConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.DashboardConfigurationSchema{}.GetDatasourceSchema()
}

func (d *dashboardConfigurationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config schemas.DashboardConfigurationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveDashboardConfigurationSpaceID(d.Client, config.SpaceID)
	util.DatasourceReading(ctx, schemas.DashboardConfigurationDataSourceName, spaceID)

	configuration, err := getDashboardConfiguration(d.Client, spaceID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load dashboard configuration", err.Error())
		return
	}

	flattenDashboardConfigurationForDataSource(configuration, &config)
	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// flattenDashboardConfigurationForDataSource copies what Octopus reports into a
// data source model, addressing the configuration by the space it belongs to,
// which is how Octopus refers to it.
func flattenDashboardConfigurationForDataSource(configuration *dashboardConfiguration, model *schemas.DashboardConfigurationDataSourceModel) {
	model.ID = types.StringValue(configuration.SpaceID)
	model.SpaceID = types.StringValue(configuration.SpaceID)
	model.HideInactiveProjects = types.BoolValue(configuration.HideInactiveProjects)
	model.IncludedEnvironmentIDs = util.FlattenStringList(configuration.IncludedEnvironmentIDs)
	model.IncludedEnvironmentTags = util.FlattenStringList(configuration.IncludedEnvironmentTags)
	model.IncludedProjectGroupIDs = util.FlattenStringList(configuration.IncludedProjectGroupIDs)
	model.IncludedProjectIDs = util.FlattenStringList(configuration.IncludedProjectIDs)
	model.IncludedProjectTags = util.FlattenStringList(configuration.IncludedProjectTags)
	model.IncludedTenantIDs = util.FlattenStringList(configuration.IncludedTenantIDs)
	model.IncludedTenantTags = util.FlattenStringList(configuration.IncludedTenantTags)

	if configuration.ProjectLimit == nil {
		model.ProjectLimit = types.Int64Null()
	} else {
		model.ProjectLimit = types.Int64Value(*configuration.ProjectLimit)
	}
}
