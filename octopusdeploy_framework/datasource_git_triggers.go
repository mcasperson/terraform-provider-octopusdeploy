package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gitTriggersDataSource struct {
	*Config
}

var _ datasource.DataSource = &gitTriggersDataSource{}
var _ datasource.DataSourceWithConfigure = &gitTriggersDataSource{}

func NewGitTriggersDataSource() datasource.DataSource {
	return &gitTriggersDataSource{}
}

func (d *gitTriggersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitTriggersDataSourceName)
}

func (d *gitTriggersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.GitTriggerSchema{}.GetDatasourceSchema()
}

func (d *gitTriggersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *gitTriggersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.GitTriggersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.GitTriggersDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveTriggerSpaceID(d.Client, data.SpaceID)

	found, err := listProjectTriggers(d.Client, spaceID, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load Git triggers", err.Error())
		return
	}

	matched := selectProjectTriggers(found, projectTriggerKindGit)
	matched = filterProjectTriggers(matched, ids, name, partialName)
	matched = pageProjectTriggers(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.GitTriggersDataSourceName, len(matched))

	elements := make([]attr.Value, 0, len(matched))
	for _, trigger := range matched {
		elements = append(elements, flattenGitTriggerForDataSource(trigger))
	}

	data.ID = triggerDataSourceID("Git Triggers")
	data.GitTriggers = types.ListValueMust(types.ObjectType{AttrTypes: schemas.GitTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// flattenGitTriggerForDataSource reports what Octopus holds for one Git
// trigger. The channel comes from the action rather than the trigger document,
// which is where the resource writes it.
func flattenGitTriggerForDataSource(trigger *triggers.ProjectTrigger) types.Object {
	channelID := types.StringNull()
	if action, ok := trigger.Action.(*actions.CreateReleaseAction); ok {
		channelID = types.StringValue(action.ChannelID)
	}

	sources := make([]attr.Value, 0)
	if filter, ok := trigger.Filter.(*filters.GitTriggerFilter); ok {
		for _, source := range filter.Sources {
			sources = append(sources, types.ObjectValueMust(schemas.GitTriggerSourceObjectType(), map[string]attr.Value{
				"deployment_action_slug": types.StringValue(source.DeploymentActionSlug),
				"git_dependency_name":    types.StringValue(source.GitDependencyName),
				"include_file_paths":     flattenTriggerStringList(source.IncludeFilePaths),
				"exclude_file_paths":     flattenTriggerStringList(source.ExcludeFilePaths),
			}))
		}
	}

	return types.ObjectValueMust(schemas.GitTriggerObjectType(), map[string]attr.Value{
		"id":          types.StringValue(trigger.GetID()),
		"name":        types.StringValue(trigger.Name),
		"description": types.StringValue(trigger.Description),
		"space_id":    types.StringValue(trigger.SpaceID),
		"project_id":  types.StringValue(trigger.ProjectID),
		"is_disabled": types.BoolValue(trigger.IsDisabled),
		"channel_id":  channelID,
		"sources":     types.ListValueMust(types.ObjectType{AttrTypes: schemas.GitTriggerSourceObjectType()}, sources),
	})
}
