package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type projectAutoCreateReleaseResource struct {
	*Config
}

func NewProjectAutoCreateReleaseResource() resource.Resource {
	return &projectAutoCreateReleaseResource{}
}

var _ resource.ResourceWithImportState = &projectAutoCreateReleaseResource{}
var _ resource.ResourceWithModifyPlan = &projectAutoCreateReleaseResource{}

func (r *projectAutoCreateReleaseResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("project_auto_create_release")
}

func (r *projectAutoCreateReleaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ProjectAutoCreateReleaseSchema{}.GetResourceSchema()
}

func (r *projectAutoCreateReleaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// resolveSpace falls back to the provider space when the configuration leaves
// space_id out, so the deployment process can be read before it is set.
func (r *projectAutoCreateReleaseResource) resolveSpace(space types.String) string {
	if !space.IsNull() && !space.IsUnknown() && space.ValueString() != "" {
		return space.ValueString()
	}
	return r.Config.SpaceID
}

// projectIDForProcess derives the project from its deployment process.
func (r *projectAutoCreateReleaseResource) projectIDForProcess(spaceID, deploymentProcessID string) (string, error) {
	deploymentProcess, err := deployments.GetDeploymentProcessByID(r.Client, spaceID, deploymentProcessID)
	if err != nil {
		return "", fmt.Errorf("unable to read deployment process %s: %w", deploymentProcessID, err)
	}
	return deploymentProcess.ProjectID, nil
}

func (r *projectAutoCreateReleaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import format: project_id
	projectID := req.ID

	// Get the project to fetch its deployment process ID
	project, err := projects.GetByID(r.Client, r.Config.SpaceID, projectID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read project during import", fmt.Sprintf("Unable to read project with ID %s: %s", projectID, err.Error()))
		return
	}

	// Create empty state with deployment process ID
	empty := &schemas.ProjectAutoCreateReleaseResourceModel{
		ID:                           types.StringValue(projectID + "-auto-create-release"),
		DeploymentProcessID:          types.StringValue(project.DeploymentProcessID),
		SpaceID:                      types.StringValue(project.SpaceID),
		ChannelID:                    types.StringNull(),
		ReleaseCreationPackageStepID: types.StringNull(),
		ReleaseCreationPackage:       []schemas.ProjectAutoCreateReleaseCreationPackage{},
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, empty)...)
}

func (r *projectAutoCreateReleaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.ProjectAutoCreateReleaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentProcessID := data.DeploymentProcessID.ValueString()
	if deploymentProcessID == "" {
		resp.Diagnostics.AddError("Invalid configuration", "deployment_process_id is required")
		return
	}
	spaceID := r.resolveSpace(data.SpaceID)

	projectID, err := r.projectIDForProcess(spaceID, deploymentProcessID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read deployment process", err.Error())
		return
	}
	defer lockProject(projectID)()

	// Read every field Octopus answered, so the write below does not reset
	// fields the client library does not know, such as DefaultPowerShellEdition.
	fields, err := getProjectFields(r.Client, spaceID, projectID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read project", fmt.Sprintf("Unable to read project with ID %s: %s", projectID, err.Error()))
		return
	}

	data.SpaceID = types.StringValue(fields.SpaceID)
	data.DeploymentProcessID = types.StringValue(fields.DeploymentProcessID)

	// Validate the auto create release configuration
	if err := r.validateAutoCreateReleaseConfiguration(ctx, &fields.Project, &data); err != nil {
		resp.Diagnostics.AddError("Invalid auto create release configuration", err.Error())
		return
	}

	strategy := expand(ctx, &data)
	if err := r.Config.claimReleaseCreation(projectID, releaseCreationSettingsOf(strategy)); err != nil {
		resp.Diagnostics.AddError("Conflicting Built-In Triggers", err.Error())
		return
	}

	updated, err := writeReleaseCreation(r.Client, spaceID, fields, strategy)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update project", fmt.Sprintf("Unable to update project with ID %s: %s", projectID, err.Error()))
		return
	}
	r.Config.recordReleaseCreationWrite(projectID, true)

	data.ID = types.StringValue(fmt.Sprintf("%s-auto-create-release", projectID))
	r.mapProjectToData(ctx, updated, &data)

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

// The ID of a deployment process names its project: deploymentprocess-Projects-1.
var autoCreateReleaseIDPattern = regexp.MustCompile(`(?i)^(deploymentprocess-projects|channels|spaces)-\d+$`)

func (r *projectAutoCreateReleaseResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var deploymentProcessID, spaceID, channelID, stepID types.String
	var packages []schemas.ProjectAutoCreateReleaseCreationPackage
	for name, target := range map[string]*types.String{
		"deployment_process_id": &deploymentProcessID, "space_id": &spaceID,
		"channel_id": &channelID, "release_creation_package_step_id": &stepID,
	} {
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(name), target)...)
	}
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("release_creation_package"), &packages)...)
	if resp.Diagnostics.HasError() {
		return
	}
	checkID := func(name string, value types.String, kind string) {
		if value.IsNull() || value.IsUnknown() {
			return
		}
		if value.ValueString() != strings.TrimSpace(value.ValueString()) || value.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root(name), fmt.Sprintf("%s must not be blank or padded", name), "Octopus trims IDs, so a padded value never converges.")
			return
		}
		if !autoCreateReleaseIDPattern.MatchString(value.ValueString()) || !strings.HasPrefix(strings.ToLower(value.ValueString()), kind+"-") {
			resp.Diagnostics.AddAttributeError(path.Root(name), fmt.Sprintf("%s must be a %s ID", name, kind), fmt.Sprintf("Got %q.", value.ValueString()))
		}
	}
	checkID("deployment_process_id", deploymentProcessID, "deploymentprocess-projects")
	checkID("channel_id", channelID, "channels")
	if !spaceID.IsNull() && !spaceID.IsUnknown() {
		if spaceID.ValueString() == "" || spaceID.ValueString() != strings.TrimSpace(spaceID.ValueString()) {
			resp.Diagnostics.AddAttributeError(path.Root("space_id"), "space_id must not be blank or padded", "Leave it out to use the provider space.")
		} else if !autoCreateReleaseIDPattern.MatchString(spaceID.ValueString()) || !strings.HasPrefix(strings.ToLower(spaceID.ValueString()), "spaces-") {
			resp.Diagnostics.AddAttributeError(path.Root("space_id"), "space_id must be a Spaces ID", fmt.Sprintf("Got %q.", spaceID.ValueString()))
		}
	}
	if !stepID.IsNull() && !stepID.IsUnknown() && (stepID.ValueString() == "" || stepID.ValueString() != strings.TrimSpace(stepID.ValueString())) {
		resp.Diagnostics.AddAttributeError(path.Root("release_creation_package_step_id"), "release_creation_package_step_id must not be blank or padded", "Leave it out; Octopus derives it from deployment_action.")
	}
	if len(packages) != 1 {
		resp.Diagnostics.AddAttributeError(path.Root("release_creation_package"), "Exactly one release_creation_package block is required", fmt.Sprintf("Got %d blocks.", len(packages)))
		return
	}
	for _, field := range []string{"deployment_action", "package_reference"} {
		value := packages[0].DeploymentAction
		if field == "package_reference" {
			value = packages[0].PackageReference
		}
		if value.IsNull() || value.IsUnknown() {
			continue
		}
		if value.ValueString() == "" && field == "deployment_action" {
			resp.Diagnostics.AddAttributeError(path.Root("release_creation_package").AtName(field), "deployment_action must not be blank", "Name the deployment action that contains the package.")
		}
		if value.ValueString() != strings.TrimSpace(value.ValueString()) {
			resp.Diagnostics.AddAttributeError(path.Root("release_creation_package").AtName(field), fmt.Sprintf("%s must not be padded", field), "Octopus matches action and package names exactly, so padding never matches.")
		}
	}
}

func (r *projectAutoCreateReleaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.ProjectAutoCreateReleaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentProcessID := state.DeploymentProcessID.ValueString()
	if deploymentProcessID == "" {
		resp.Diagnostics.AddError("Invalid state", "deployment_process_id is required")
		return
	}
	spaceID := r.resolveSpace(state.SpaceID)

	projectID, err := r.projectIDForProcess(spaceID, deploymentProcessID)
	if err != nil {
		if errors.IsNotFound(err) {
			// Octopus deletes the deployment process together with its project
			tflog.Info(ctx, fmt.Sprintf("Deployment process %s not found, removing from state", deploymentProcessID))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read deployment process", err.Error())
		return
	}

	project, err := projects.GetByID(r.Client, spaceID, projectID)
	if err != nil {
		if errors.IsNotFound(err) {
			tflog.Info(ctx, fmt.Sprintf("Project %s not found, removing from state", projectID))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read project", fmt.Sprintf("Unable to read project with ID %s: %s", projectID, err.Error()))
		return
	}

	// Check if auto create release is still configured
	if !r.isAutoCreateReleaseConfigured(project) {
		tflog.Info(ctx, fmt.Sprintf("Auto create release not configured for project %s, removing from state", projectID))
		resp.State.RemoveResource(ctx)
		return
	}

	// Map project data to state
	r.mapProjectToData(ctx, project, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *projectAutoCreateReleaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data schemas.ProjectAutoCreateReleaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentProcessID := data.DeploymentProcessID.ValueString()
	if deploymentProcessID == "" {
		resp.Diagnostics.AddError("Invalid configuration", "deployment_process_id is required")
		return
	}
	spaceID := r.resolveSpace(data.SpaceID)

	projectID, err := r.projectIDForProcess(spaceID, deploymentProcessID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read deployment process", err.Error())
		return
	}
	defer lockProject(projectID)()

	fields, err := getProjectFields(r.Client, spaceID, projectID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read project", fmt.Sprintf("Unable to read project with ID %s: %s", projectID, err.Error()))
		return
	}
	if !fields.AutoCreateRelease && !r.Config.releaseCreationWasCleared(projectID) {
		resp.Diagnostics.AddError("Auto Create Release Was Switched Off", fmt.Sprintf(
			"Automatic Release Creation of project %s is off, and it was on when the plan was made. Nothing was changed, so that it is not switched on again by accident. Plan again to see the difference.", projectID))
		return
	}

	// Validate the auto create release configuration
	if err := r.validateAutoCreateReleaseConfiguration(ctx, &fields.Project, &data); err != nil {
		resp.Diagnostics.AddError("Invalid auto create release configuration", err.Error())
		return
	}

	strategy := expand(ctx, &data)
	if err := r.Config.claimReleaseCreation(projectID, releaseCreationSettingsOf(strategy)); err != nil {
		resp.Diagnostics.AddError("Conflicting Built-In Triggers", err.Error())
		return
	}

	updated, err := writeReleaseCreation(r.Client, spaceID, fields, strategy)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update project", fmt.Sprintf("Unable to update project with ID %s: %s", projectID, err.Error()))
		return
	}
	r.Config.recordReleaseCreationWrite(projectID, true)

	r.mapProjectToData(ctx, updated, &data)

	// The ID is computed and the plan leaves it unknown on an update, so it must be set here
	// as Create does, or Terraform rejects the result with "provider still indicated an unknown value".
	data.ID = types.StringValue(fmt.Sprintf("%s-auto-create-release", projectID))

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func (r *projectAutoCreateReleaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.ProjectAutoCreateReleaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentProcessID := state.DeploymentProcessID.ValueString()
	if deploymentProcessID == "" {
		resp.Diagnostics.AddError("Invalid state", "deployment_process_id is required")
		return
	}
	spaceID := r.resolveSpace(state.SpaceID)

	projectID, err := r.projectIDForProcess(spaceID, deploymentProcessID)
	if err != nil {
		if errors.IsNotFound(err) {
			// The setting is a property of the project, so it is gone with it.
			return
		}
		resp.Diagnostics.AddError("Failed to read deployment process", err.Error())
		return
	}
	defer lockProject(projectID)()

	fields, err := getProjectFields(r.Client, spaceID, projectID)
	if err != nil {
		if errors.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to read project", fmt.Sprintf("Unable to read project with ID %s: %s", projectID, err.Error()))
		return
	}

	if !fields.AutoCreateRelease {
		return
	}
	if r.Config.releaseCreationWasWritten(projectID) {
		// Another resource, such as octopusdeploy_built_in_trigger, replaces this one.
		return
	}

	if _, err := writeReleaseCreation(r.Client, spaceID, fields, nil); err != nil {
		resp.Diagnostics.AddError("Failed to update project", fmt.Sprintf("Unable to update project with ID %s: %s", projectID, err.Error()))
		return
	}
	r.Config.recordReleaseCreationWrite(projectID, false)

	resp.State.RemoveResource(ctx)
}

func (r *projectAutoCreateReleaseResource) mapProjectToData(ctx context.Context, project *projects.Project, data *schemas.ProjectAutoCreateReleaseResourceModel) {
	data.SpaceID = types.StringValue(project.SpaceID)
	data.DeploymentProcessID = types.StringValue(project.DeploymentProcessID)
	flatten(ctx, project.ReleaseCreationStrategy, data)
}
