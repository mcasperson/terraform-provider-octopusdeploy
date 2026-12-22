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

type externalFeedCreateReleaseTriggersDataSource struct {
	*Config
}

var _ datasource.DataSource = &externalFeedCreateReleaseTriggersDataSource{}
var _ datasource.DataSourceWithConfigure = &externalFeedCreateReleaseTriggersDataSource{}

func NewExternalFeedCreateReleaseTriggersDataSource() datasource.DataSource {
	return &externalFeedCreateReleaseTriggersDataSource{}
}

func (d *externalFeedCreateReleaseTriggersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ExternalFeedCreateReleaseTriggersDataSourceName)
}

func (d *externalFeedCreateReleaseTriggersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ExternalFeedCreateReleaseTriggerSchema{}.GetDatasourceSchema()
}

func (d *externalFeedCreateReleaseTriggersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *externalFeedCreateReleaseTriggersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.ExternalFeedCreateReleaseTriggersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.ExternalFeedCreateReleaseTriggersDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveTriggerSpaceID(d.Client, data.SpaceID)

	found, err := listProjectTriggers(d.Client, spaceID, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load external feed create release triggers", err.Error())
		return
	}

	matched := selectProjectTriggers(found, projectTriggerKindExternalFeed)
	matched = filterProjectTriggers(matched, ids, name, partialName)
	matched = pageProjectTriggers(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.ExternalFeedCreateReleaseTriggersDataSourceName, len(matched))

	elements := make([]attr.Value, 0, len(matched))
	for _, trigger := range matched {
		elements = append(elements, flattenExternalFeedCreateReleaseTriggerForDataSource(trigger))
	}

	data.ID = triggerDataSourceID("External Feed Create Release Triggers")
	data.FeedTriggers = types.ListValueMust(types.ObjectType{AttrTypes: schemas.ExternalFeedCreateReleaseTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// flattenExternalFeedCreateReleaseTriggerForDataSource reports what Octopus
// holds for one external feed create release trigger. Octopus keeps the watched
// packages in one collection; a package reference of an empty string means the
// action's primary package, which is what the resource writes as primary_package,
// so the collection is split the same way here.
func flattenExternalFeedCreateReleaseTriggerForDataSource(trigger *triggers.ProjectTrigger) types.Object {
	channelID := types.StringNull()
	if action, ok := trigger.Action.(*actions.CreateReleaseAction); ok {
		channelID = types.StringValue(action.ChannelID)
	}

	packages := []attr.Value{}
	primaryPackages := []attr.Value{}
	if filter, ok := trigger.Filter.(*filters.FeedTriggerFilter); ok {
		for _, watched := range filter.Packages {
			if watched.PackageReference == "" {
				primaryPackages = append(primaryPackages, types.ObjectValueMust(schemas.ExternalFeedPrimaryPackageObjectType(), map[string]attr.Value{
					"deployment_action_slug": types.StringValue(watched.DeploymentActionSlug),
				}))

				continue
			}

			packages = append(packages, types.ObjectValueMust(schemas.ExternalFeedPackageObjectType(), map[string]attr.Value{
				"deployment_action_slug": types.StringValue(watched.DeploymentActionSlug),
				"package_reference":      types.StringValue(watched.PackageReference),
			}))
		}
	}

	return types.ObjectValueMust(schemas.ExternalFeedCreateReleaseTriggerObjectType(), map[string]attr.Value{
		"id":              types.StringValue(trigger.GetID()),
		"name":            types.StringValue(trigger.Name),
		"description":     types.StringValue(trigger.Description),
		"space_id":        types.StringValue(trigger.SpaceID),
		"project_id":      types.StringValue(trigger.ProjectID),
		"is_disabled":     types.BoolValue(trigger.IsDisabled),
		"channel_id":      channelID,
		"package":         types.ListValueMust(types.ObjectType{AttrTypes: schemas.ExternalFeedPackageObjectType()}, packages),
		"primary_package": types.ListValueMust(types.ObjectType{AttrTypes: schemas.ExternalFeedPrimaryPackageObjectType()}, primaryPackages),
	})
}
