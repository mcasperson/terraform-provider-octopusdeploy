package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type builtInFeedDataSource struct {
	*Config
}

func NewBuiltInFeedDataSource() datasource.DataSource {
	return &builtInFeedDataSource{}
}

func (d *builtInFeedDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.BuiltInFeedDataSourceName)
}

func (d *builtInFeedDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *builtInFeedDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.BuiltInFeedSchema{}.GetDatasourceSchema()
}

func (d *builtInFeedDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config schemas.BuiltInFeedDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveBuiltInFeedSpaceID(d.Client, config.SpaceID)
	util.DatasourceReading(ctx, schemas.BuiltInFeedDataSourceName, spaceID)

	feed, err := findBuiltInFeed(d.Client, spaceID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load built-in feed", err.Error())
		return
	}

	flattenBuiltInFeedForDataSource(feed, &config)
	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

func flattenBuiltInFeedForDataSource(feed *builtInFeed, model *schemas.BuiltInFeedDataSourceModel) {
	model.ID = types.StringValue(feed.SpaceID)
	model.SpaceID = types.StringValue(feed.SpaceID)
	model.FeedID = types.StringValue(feed.ID)
	model.Name = types.StringValue(feed.Name)
	model.IsBuiltInRepoSyncEnabled = types.BoolValue(feed.IsBuiltInRepoSyncEnabled)
	model.DeleteUnreleasedPackagesAfterDays = types.Int64PointerValue(feed.DeleteUnreleasedPackagesAfterDays)
	model.DeletePackagesAssociatedWithReleases = types.BoolPointerValue(feed.DeletePackagesAssociatedWithReleases)
}
