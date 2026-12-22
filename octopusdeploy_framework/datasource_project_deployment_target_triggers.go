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

type projectDeploymentTargetTriggersDataSource struct {
	*Config
}

var _ datasource.DataSource = &projectDeploymentTargetTriggersDataSource{}
var _ datasource.DataSourceWithConfigure = &projectDeploymentTargetTriggersDataSource{}

func NewProjectDeploymentTargetTriggersDataSource() datasource.DataSource {
	return &projectDeploymentTargetTriggersDataSource{}
}

func (d *projectDeploymentTargetTriggersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ProjectDeploymentTargetTriggersDataSourceName)
}

func (d *projectDeploymentTargetTriggersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ProjectDeploymentTargetTriggerSchema{}.GetDatasourceSchema()
}

func (d *projectDeploymentTargetTriggersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *projectDeploymentTargetTriggersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.ProjectDeploymentTargetTriggersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.ProjectDeploymentTargetTriggersDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveTriggerSpaceID(d.Client, data.SpaceID)

	found, err := listProjectTriggers(d.Client, spaceID, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment target triggers", err.Error())
		return
	}

	matched := selectProjectTriggers(found, projectTriggerKindDeploymentTarget)
	matched = filterProjectTriggers(matched, ids, name, partialName)
	matched = pageProjectTriggers(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.ProjectDeploymentTargetTriggersDataSourceName, len(matched))

	elements := make([]attr.Value, 0, len(matched))
	for _, trigger := range matched {
		elements = append(elements, flattenProjectDeploymentTargetTriggerForDataSource(trigger))
	}

	data.ID = triggerDataSourceID("Deployment Target Triggers")
	data.TriggerTargets = types.ListValueMust(types.ObjectType{AttrTypes: schemas.ProjectDeploymentTargetTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// flattenProjectDeploymentTargetTriggerForDataSource reports what Octopus holds
// for one deployment target trigger. The four filter collections restrict which
// targets the trigger reacts to and are separate from what the trigger then
// does, which is only the redeploy flag held by the action.
func flattenProjectDeploymentTargetTriggerForDataSource(trigger *triggers.ProjectTrigger) types.Object {
	shouldRedeploy := types.BoolValue(false)
	if action, ok := trigger.Action.(*actions.AutoDeployAction); ok {
		shouldRedeploy = types.BoolValue(action.ShouldRedeploy)
	}

	environmentIDs := []string{}
	eventCategories := []string{}
	eventGroups := []string{}
	roles := []string{}
	if filter, ok := trigger.Filter.(*filters.DeploymentTargetFilter); ok {
		environmentIDs = filter.Environments
		eventCategories = filter.EventCategories
		eventGroups = filter.EventGroups
		roles = filter.Roles
	}

	return types.ObjectValueMust(schemas.ProjectDeploymentTargetTriggerObjectType(), map[string]attr.Value{
		"id":               types.StringValue(trigger.GetID()),
		"name":             types.StringValue(trigger.Name),
		"description":      types.StringValue(trigger.Description),
		"space_id":         types.StringValue(trigger.SpaceID),
		"project_id":       types.StringValue(trigger.ProjectID),
		"is_disabled":      types.BoolValue(trigger.IsDisabled),
		"should_redeploy":  shouldRedeploy,
		"event_groups":     flattenTriggerStringList(eventGroups),
		"event_categories": flattenTriggerStringList(eventCategories),
		"roles":            flattenTriggerStringList(roles),
		"environment_ids":  flattenTriggerStringList(environmentIDs),
	})
}
