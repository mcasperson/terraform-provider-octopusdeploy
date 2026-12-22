package octopusdeploy_framework

import (
	"context"
	"slices"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type builtInTriggersDataSource struct {
	*Config
}

var _ datasource.DataSource = &builtInTriggersDataSource{}
var _ datasource.DataSourceWithConfigure = &builtInTriggersDataSource{}

func NewBuiltInTriggersDataSource() datasource.DataSource {
	return &builtInTriggersDataSource{}
}

func (d *builtInTriggersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.BuiltInTriggersDataSourceName)
}

func (d *builtInTriggersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.BuiltInTriggerSchema{}.GetDatasourceSchema()
}

func (d *builtInTriggersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *builtInTriggersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.BuiltInTriggersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)

	util.DatasourceReading(ctx, schemas.BuiltInTriggersDataSourceName, struct {
		IDs       []string
		ProjectID string
	}{ids, data.ProjectID.ValueString()})

	spaceID := resolveTriggerSpaceID(d.Client, data.SpaceID)

	// A built-in trigger is not a document of its own: it is the release
	// creation strategy of the project, which is what the
	// octopusdeploy_built_in_trigger resource writes.
	project, err := projects.GetByID(d.Client, spaceID, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load the project of the built-in trigger", err.Error())
		return
	}

	elements := []attr.Value{}
	if hasBuiltInTrigger(project) && (len(ids) == 0 || slices.Contains(ids, project.GetID())) {
		elements = append(elements, flattenBuiltInTriggerForDataSource(project))
	}

	util.DatasourceResultCount(ctx, schemas.BuiltInTriggersDataSourceName, len(elements))

	data.ID = triggerDataSourceID("Built-in Triggers")
	data.BuiltInTriggers = types.ListValueMust(types.ObjectType{AttrTypes: schemas.BuiltInTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// hasBuiltInTrigger reports whether a project's release creation strategy is a
// trigger. A strategy without a package watches nothing, which is the same test
// the resource uses to decide whether its trigger still exists.
func hasBuiltInTrigger(project *projects.Project) bool {
	if project == nil || project.ReleaseCreationStrategy == nil {
		return false
	}

	return project.ReleaseCreationStrategy.ReleaseCreationPackage != nil
}

// flattenBuiltInTriggerForDataSource identifies the trigger by its project,
// because a project holds one strategy and that is the id the resource imports
// by.
func flattenBuiltInTriggerForDataSource(project *projects.Project) types.Object {
	strategy := project.ReleaseCreationStrategy

	packageStepID := types.StringNull()
	if strategy.ReleaseCreationPackageStepID != "" {
		packageStepID = types.StringValue(strategy.ReleaseCreationPackageStepID)
	}

	return types.ObjectValueMust(schemas.BuiltInTriggerObjectType(), map[string]attr.Value{
		"id":                               types.StringValue(project.GetID()),
		"space_id":                         types.StringValue(project.SpaceID),
		"project_id":                       types.StringValue(project.GetID()),
		"channel_id":                       types.StringValue(strategy.ChannelID),
		"release_creation_package_step_id": packageStepID,
		"release_creation_package": types.ObjectValueMust(schemas.ReleaseCreationPackageObjectType(), map[string]attr.Value{
			"deployment_action": types.StringValue(strategy.ReleaseCreationPackage.DeploymentAction),
			"package_reference": types.StringValue(strategy.ReleaseCreationPackage.PackageReference),
		}),
	})
}
