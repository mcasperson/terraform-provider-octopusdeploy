package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type webhookTriggerResource struct {
	*Config
}

func NewWebhookTriggerResource() resource.Resource {
	return &webhookTriggerResource{}
}

var (
	_ resource.ResourceWithImportState    = &webhookTriggerResource{}
	_ resource.ResourceWithValidateConfig = &webhookTriggerResource{}
)

func (r *webhookTriggerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("webhook_trigger")
}

func (r *webhookTriggerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.WebhookTriggerSchema{}.GetResourceSchema()
}

func (r *webhookTriggerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the ID of a trigger in the provider's space, or the ID of its
// space and its own ID separated by a colon.
func (r *webhookTriggerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "TriggerId", "ProjectTriggers-1")
}

func (r *webhookTriggerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.WebhookTriggerResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Values only known at apply time can't be checked here; the server validates them anyway.
	if data.Secret.IsUnknown() || data.RequireApiKey.IsUnknown() {
		return
	}

	requireApiKey := data.RequireApiKey.ValueBool()
	hasSecret := !data.Secret.IsNull()

	if requireApiKey && hasSecret {
		resp.Diagnostics.AddAttributeError(
			path.Root("secret"),
			"Invalid webhook trigger configuration",
			"A webhook trigger cannot have both 'secret' and 'require_api_key' set to true.",
		)
		return
	}

	if !requireApiKey && !hasSecret {
		resp.Diagnostics.AddAttributeError(
			path.Root("secret"),
			"missing webhook trigger authentication",
			"A webhook trigger requires either a 'secret' or 'require_api_key' to be true.",
		)
	}
}

// webhookTriggerAuthProblem repeats the ValidateConfig check for the apply,
// where values that were unknown while planning are known. A secret that was
// unknown at plan time reaches Create or Update as any value, including the
// empty one that ValidateConfig would have refused, and Octopus answers such a
// write with a 400 that names neither attribute; the check here refuses it with
// the same message the plan makes.
func webhookTriggerAuthProblem(data *schemas.WebhookTriggerResourceModel) string {
	if data.RequireApiKey.ValueBool() {
		return ""
	}

	if data.Secret.IsNull() || data.Secret.ValueString() == "" {
		return "A webhook trigger requires either a 'secret' or 'require_api_key' to be true."
	}

	return schemas.WebhookSecretProblem(data.Secret.ValueString())
}

func (r *webhookTriggerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.WebhookTriggerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if problem := webhookTriggerAuthProblem(data); problem != "" {
		resp.Diagnostics.AddError("invalid webhook trigger authentication", problem)
		return
	}

	client := r.Config.Client

	project, err := projects.GetByID(client, data.SpaceId.ValueString(), data.ProjectId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("could not find project", err.Error())
		return
	}

	action := expandRunRunbookAction(data)
	filter := expandWebhookTriggerFilter(data)

	tflog.Info(ctx, fmt.Sprintf("creating webhook trigger: %s", data.Name.ValueString()))

	projectTrigger := triggers.NewProjectTrigger(
		data.Name.ValueString(),
		data.Description.ValueString(),
		data.IsDisabled.ValueBool(),
		project,
		action,
		filter,
	)

	createdWebhookTrigger, err := triggers.Add(client, projectTrigger)
	if err != nil {
		resp.Diagnostics.AddError("unable to create webhook trigger", err.Error())
		return
	}

	if err := flattenWebhookTrigger(createdWebhookTrigger, data); err != nil {
		resp.Diagnostics.AddError("unable to create webhook trigger", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("webhook trigger created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *webhookTriggerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.WebhookTriggerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading webhook trigger (%s)", data.ID))

	client := r.Config.Client

	webhookTrigger, err := triggers.GetById(client, data.SpaceId.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "webhook trigger"); err != nil {
			resp.Diagnostics.AddError("unable to load webhook trigger", err.Error())
		}
		return
	}

	if err := flattenWebhookTrigger(webhookTrigger, data); err != nil {
		resp.Diagnostics.AddError("unable to load webhook trigger", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *webhookTriggerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data *schemas.WebhookTriggerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating webhook trigger '%s'", data.ID.ValueString()))

	if problem := webhookTriggerAuthProblem(data); problem != "" {
		resp.Diagnostics.AddError("invalid webhook trigger authentication", problem)
		return
	}

	client := r.Config.Client

	project, err := projects.GetByID(client, data.SpaceId.ValueString(), data.ProjectId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("could not find project", err.Error())
		return
	}

	webhookTrigger := triggers.NewProjectTrigger(
		data.Name.ValueString(),
		data.Description.ValueString(),
		data.IsDisabled.ValueBool(),
		project,
		expandRunRunbookAction(data),
		expandWebhookTriggerFilter(data),
	)
	webhookTrigger.ID = data.ID.ValueString()

	updatedWebhookTrigger, err := internal.UpdateProjectTrigger(client, webhookTrigger)
	if err != nil {
		resp.Diagnostics.AddError("unable to update webhook trigger", err.Error())
		return
	}

	if err := flattenWebhookTrigger(updatedWebhookTrigger, data); err != nil {
		resp.Diagnostics.AddError("unable to update webhook trigger", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("webhook trigger updated (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *webhookTriggerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.WebhookTriggerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := r.Config.Client

	// A trigger that is already gone, for example with its project, is deleted.
	if err := triggers.DeleteById(client, data.SpaceId.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete webhook trigger", err.Error())
		return
	}
}

// flattenWebhookTrigger writes what Octopus answered into data, which holds the
// planned or the prior values. Every kind of trigger lives in one collection, so
// an imported ID can name a trigger of another kind.
func flattenWebhookTrigger(trigger *triggers.ProjectTrigger, data *schemas.WebhookTriggerResourceModel) error {
	filter, ok := trigger.Filter.(*filters.WebhookTriggerFilter)
	if !ok {
		return fmt.Errorf("project trigger %s in space %s is not a webhook trigger", trigger.GetID(), trigger.SpaceID)
	}
	action, ok := trigger.Action.(*actions.RunRunbookAction)
	if !ok {
		return fmt.Errorf("the webhook trigger %s in space %s does not run a runbook, which this resource cannot manage", trigger.GetID(), trigger.SpaceID)
	}

	// A runbook action can select its runbook by tags instead of by ID, and the
	// client library does not carry the tags, so such a trigger reads as an empty
	// runbook. Storing that would put a value in the state that the schema
	// refuses and that no configuration could name, so the read stops here.
	if action.Runbook == "" {
		return fmt.Errorf("the webhook trigger %s in space %s selects its runbook by tags, which this resource cannot manage", trigger.GetID(), trigger.SpaceID)
	}

	data.ID = types.StringValue(trigger.GetID())
	data.Name = keepUntrimmedValue(data.Name, trigger.Name)
	data.Description = keepUntrimmedValue(data.Description, trigger.Description)
	data.ProjectId = keepIDCase(data.ProjectId, trigger.ProjectID)
	data.SpaceId = keepIDCase(data.SpaceId, trigger.SpaceID)
	data.IsDisabled = types.BoolValue(trigger.IsDisabled)
	data.WebhookId = types.StringValue(filter.WebhookID)
	data.RequireApiKey = types.BoolValue(filter.RequireAPIKey)
	data.RunRunbookAction = flattenRunRunbookAction(action, data.RunRunbookAction)
	data.TenantIds = keepEqualIDSet(data.TenantIds, action.Tenants)
	return nil
}

func expandWebhookTriggerFilter(data *schemas.WebhookTriggerResourceModel) *filters.WebhookTriggerFilter {
	if data.RequireApiKey.ValueBool() {
		return filters.NewWebhookTriggerFilter(true, nil)
	}

	return filters.NewWebhookTriggerFilter(false, core.NewSensitiveValue(data.Secret.ValueString()))
}

func expandRunRunbookAction(data *schemas.WebhookTriggerResourceModel) *actions.RunRunbookAction {
	action := actions.NewRunRunbookAction()

	if data.RunRunbookAction != nil {
		action.Runbook = data.RunRunbookAction.RunbookId.ValueString()

		if !data.RunRunbookAction.TargetEnvironmentIds.IsNull() && !data.RunRunbookAction.TargetEnvironmentIds.IsUnknown() {
			action.Environments = util.ExpandStringList(data.RunRunbookAction.TargetEnvironmentIds)
		}
	}
	if !data.TenantIds.IsNull() && !data.TenantIds.IsUnknown() {
		action.Tenants = util.ExpandStringList(data.TenantIds)
	}

	return action
}

func flattenRunRunbookAction(action *actions.RunRunbookAction, current *schemas.RunRunbookActionModel) *schemas.RunRunbookActionModel {
	if current == nil {
		current = &schemas.RunRunbookActionModel{RunbookId: types.StringNull(), TargetEnvironmentIds: types.ListNull(types.StringType)}
	}

	return &schemas.RunRunbookActionModel{
		RunbookId:            keepIDCase(current.RunbookId, action.Runbook),
		TargetEnvironmentIds: keepEqualIDSet(current.TargetEnvironmentIds, action.Environments),
	}
}
