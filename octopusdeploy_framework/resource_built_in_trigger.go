package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type builtInTriggerResource struct {
	*Config
}

func NewBuiltInTriggerResource() resource.Resource {
	return &builtInTriggerResource{}
}

var _ resource.ResourceWithImportState = &builtInTriggerResource{}
var _ resource.ResourceWithModifyPlan = &builtInTriggerResource{}

func (r *builtInTriggerResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("built_in_trigger")
}

func (r *builtInTriggerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.BuiltInTriggerSchema{}.GetResourceSchema()
}

func (r *builtInTriggerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the ID of a project in the provider's space, or the ID of its
// space and its own ID separated by a colon.
func (r *builtInTriggerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	empty := &schemas.BuiltInTriggerResourceModel{
		ReleaseCreationPackage: schemas.ReleaseCreationPackageModel{},
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, empty)...)
	importFromTriggerSpace(ctx, req, resp, "project_id", "ProjectId", "Projects-1")
}

func (r *builtInTriggerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.BuiltInTriggerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.write(&data, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

// write gives the project the planned setting, and changes nothing when Octopus would answer another one.
func (r *builtInTriggerResource) write(data *schemas.BuiltInTriggerResourceModel, isUpdate bool) (diags diag.Diagnostics) {
	projectID := data.ProjectID.ValueString()
	defer lockProject(projectID)()

	project, err := getProjectFields(r.Client, data.SpaceID.ValueString(), projectID)
	if err != nil {
		diags.AddError("Failed to read associated project for built-in trigger", err.Error())
		return
	}

	if isUpdate && !project.AutoCreateRelease && !r.Config.releaseCreationWasCleared(project.ID) {
		diags.AddError("Built-In Trigger Was Switched Off", fmt.Sprintf(
			"Automatic Release Creation of project %s is off, and it was on when the plan was made. Nothing was changed, so that it is not switched on again by accident. "+
				"Plan again to see the difference. This also happens when octopusdeploy_project sets auto_create_release to false, so leave that attribute out.", project.ID))
		return
	}

	action := findWatchedAction(r.Client, project.SpaceID, &project.Project, data.ReleaseCreationPackage.DeploymentAction.ValueString())
	diags.Append(checkWatchedAction(action, data)...)
	if diags.HasError() {
		return
	}
	if warning := inactiveTriggerWarning(&project.Project, action); warning != "" {
		diags.AddWarning(inactiveTriggerSummary, warning)
	}
	strategy := expandBuiltInTrigger(data)
	if err := r.Config.claimReleaseCreation(project.ID, releaseCreationSettingsOf(strategy)); err != nil {
		diags.AddError("Conflicting Built-In Triggers", err.Error())
		return
	}

	updated, err := writeReleaseCreation(r.Client, project.SpaceID, project, strategy)
	if err != nil {
		diags.AddError("Failed to update associated project for built-in trigger", err.Error())
		return
	}
	r.Config.recordReleaseCreationWrite(project.ID, true)

	if !mapBuiltInTriggerToState(updated, data) {
		diags.AddError("Failed to map built-in trigger from updated project", "Release strategy or package are missing")
	}
	return
}

const inactiveTriggerSummary = "Built-In Trigger Creates No Releases"

// inactiveTriggerWarning describes why Octopus ignores a trigger that it stores without an error.
func inactiveTriggerWarning(project *projects.Project, action *watchedAction) string {
	switch {
	case project.IsDisabled:
		return fmt.Sprintf("Project %s is disabled. Octopus creates no releases for a new package until the project is enabled.", project.ID)
	case action != nil && action.IsDisabled:
		return fmt.Sprintf("Step %q of project %s is disabled. Octopus creates no releases for a new package until the step is enabled.", action.Name, project.ID)
	}
	return ""
}

// checkWatchedAction refuses values that Octopus accepts and then answers differently. The trigger would be active, and
// Terraform would report an inconsistent result.
func checkWatchedAction(action *watchedAction, data *schemas.BuiltInTriggerResourceModel) (diags diag.Diagnostics) {
	if action == nil {
		// Octopus refuses an action that it can't find.
		return
	}
	if stepID := data.ReleaseCreationPackageStepID.ValueString(); stepID != "" && stepID != action.ID {
		diags.AddAttributeError(path.Root("release_creation_package_step_id"), "Not the ID of the Watched Action", fmt.Sprintf(
			"Octopus works this value out from deployment_action, and it is %q for %q. Leave the attribute out.", action.ID, action.Name))
	}
	if reference := data.ReleaseCreationPackage.PackageReference.ValueString(); reference != "" {
		for _, item := range action.Packages {
			if strings.EqualFold(item.ID, reference) && item.Name != reference {
				diags.AddAttributeError(path.Root("release_creation_package").AtName("package_reference"), "ID of a Package Reference", fmt.Sprintf(
					"%q is the ID of a package reference. Use its name instead, which is %q. The primary package of a step has an empty name, and the attribute can then be left out.", reference, item.Name))
			}
		}
	}
	return
}

// ModifyPlan refuses two resources that give one project different settings, and warns about what the plan cannot show.
func (r *builtInTriggerResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil || req.Plan.Raw.IsNull() {
		return
	}
	// The whole model can't be read, because release_creation_package can be unknown.
	var projectID, spaceID, channelID, action, reference types.String
	for attribute, value := range map[string]*types.String{"project_id": &projectID, "space_id": &spaceID, "channel_id": &channelID} {
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attribute), value)...)
	}
	var watched types.Object
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("release_creation_package"), &watched)...)
	if resp.Diagnostics.HasError() || projectID.IsUnknown() || channelID.IsUnknown() || watched.IsUnknown() {
		return
	}
	action, _ = watched.Attributes()["deployment_action"].(types.String)
	reference, _ = watched.Attributes()["package_reference"].(types.String)
	if action.IsUnknown() || reference.IsUnknown() {
		return
	}

	// A failure here is reported by the read or the write.
	project, err := projects.GetByID(r.Client, spaceID.ValueString(), projectID.ValueString())
	if err != nil {
		return
	}
	planned := releaseCreationSettings{channelID.ValueString(), action.ValueString(), reference.ValueString()}
	if err := r.Config.claimReleaseCreation(project.ID, planned); err != nil {
		resp.Diagnostics.AddError("Conflicting Built-In Triggers", err.Error())
		return
	}

	if held := project.ReleaseCreationStrategy; req.State.Raw.IsNull() && project.AutoCreateRelease && held != nil && held.ReleaseCreationPackage != nil {
		watches := held.ReleaseCreationPackage
		sameAction := planned.action == watches.DeploymentAction || planned.action == held.ReleaseCreationPackageStepID
		if !strings.EqualFold(planned.channel, held.ChannelID) || !sameAction || planned.reference != watches.PackageReference {
			resp.Diagnostics.AddWarning("Existing Built-In Trigger Is Replaced", fmt.Sprintf(
				"Project %s already has a built-in trigger, and the apply replaces it. It watches package reference %q of step %q and creates releases in channel %q. A project has only one built-in trigger.",
				project.ID, watches.PackageReference, watches.DeploymentAction, held.ChannelID))
		}
	}
	if warning := inactiveTriggerWarning(project, findWatchedAction(r.Client, project.SpaceID, project, planned.action)); warning != "" {
		resp.Diagnostics.AddWarning(inactiveTriggerSummary, warning)
	}
}

func (r *builtInTriggerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.BuiltInTriggerResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectId := state.ProjectID.ValueString()
	project, err := projects.GetByID(r.Client, state.SpaceID.ValueString(), projectId)
	if err != nil {
		if errors.IsNotFound(err) {
			tflog.Info(ctx, fmt.Sprintf("project (%s) of the built-in trigger not found, removing from state ...", projectId))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read associated project for built-in trigger", err.Error())
		return
	}

	exists := mapBuiltInTriggerToState(project, &state)
	if !exists {
		// Remove from state when release creation strategy or associated package are missing from the project
		tflog.Info(ctx, fmt.Sprintf("unable to find built-in trigger from project (id: %s), removing from state ...", projectId))
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *builtInTriggerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data schemas.BuiltInTriggerResourceModel
	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.write(&data, true)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func (r *builtInTriggerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.BuiltInTriggerResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := state.ProjectID.ValueString()
	defer lockProject(projectID)()

	project, err := getProjectFields(r.Client, state.SpaceID.ValueString(), projectID)
	if err != nil {
		// The trigger is a setting of the project, so it is gone with the project.
		if errors.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to read associated project for built-in trigger", err.Error())
		return
	}

	if !project.AutoCreateRelease {
		return
	}
	if r.Config.releaseCreationWasWritten(project.ID) {
		tflog.Info(ctx, fmt.Sprintf("another resource of this run wrote the built-in trigger of project %s, so it is kept", project.ID))
		return
	}

	if _, err := writeReleaseCreation(r.Client, project.SpaceID, project, nil); err != nil {
		resp.Diagnostics.AddError("Error updating project to remove release creation strategy(built-in trigger)", err.Error())
		return
	}
	r.Config.recordReleaseCreationWrite(project.ID, false)
}

func expandBuiltInTrigger(data *schemas.BuiltInTriggerResourceModel) *projects.ReleaseCreationStrategy {
	return &projects.ReleaseCreationStrategy{
		ReleaseCreationPackageStepID: data.ReleaseCreationPackageStepID.ValueString(),
		ChannelID:                    data.ChannelID.ValueString(),
		ReleaseCreationPackage: &packages.DeploymentActionPackage{
			DeploymentAction: data.ReleaseCreationPackage.DeploymentAction.ValueString(),
			PackageReference: data.ReleaseCreationPackage.PackageReference.ValueString(),
		},
	}
}

func mapBuiltInTriggerToState(project *projects.Project, state *schemas.BuiltInTriggerResourceModel) bool {
	if project.ReleaseCreationStrategy == nil {
		return false
	}

	if project.ReleaseCreationStrategy.ReleaseCreationPackage == nil {
		return false
	}

	releaseStrategy := project.ReleaseCreationStrategy

	// Octopus answers its own value when the configuration names an empty one.
	if configured := state.ReleaseCreationPackageStepID; configured.IsNull() || configured.IsUnknown() || configured.ValueString() != "" {
		state.ReleaseCreationPackageStepID = types.StringValue(releaseStrategy.ReleaseCreationPackageStepID)
	}

	imported := state.ChannelID.IsNull()
	state.ChannelID = keepIDCase(state.ChannelID, releaseStrategy.ChannelID)
	// Octopus answers an empty reference for the primary package of the step, which
	// a configuration can also leave out. An import has no channel yet.
	if reference := releaseStrategy.ReleaseCreationPackage.PackageReference; reference != "" || imported || !state.ReleaseCreationPackage.PackageReference.IsNull() {
		state.ReleaseCreationPackage.PackageReference = types.StringValue(reference)
	}
	// A configuration can name the action by its ID, and Octopus answers the name.
	if configured := state.ReleaseCreationPackage.DeploymentAction.ValueString(); configured == "" || configured != releaseStrategy.ReleaseCreationPackageStepID {
		state.ReleaseCreationPackage.DeploymentAction = types.StringValue(releaseStrategy.ReleaseCreationPackage.DeploymentAction)
	}
	if imported {
		// An import can name the project by its slug.
		state.ProjectID = types.StringValue(project.ID)
	}
	state.SpaceID = keepIDCase(state.SpaceID, project.SpaceID)

	return true
}
