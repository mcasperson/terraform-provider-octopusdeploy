package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/credentials"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &projectResource{}
var _ resource.ResourceWithImportState = &projectResource{}
var _ resource.ResourceWithModifyPlan = &projectResource{}

type projectResource struct {
	*Config
}

func NewProjectResource() resource.Resource {
	return &projectResource{}
}

func (r *projectResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ProjectResourceName)
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ProjectSchema{}.GetResourceSchema()
}

func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var configuredIcon types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("icon"), &configuredIcon)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(validateProjectTemplate(plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	project := expandProject(ctx, plan)
	// PersistenceSettings.Password doesn't return from API so this is work around
	persistenceSettings := project.PersistenceSettings
	gitSettings, isGit := persistenceSettings.(projects.GitPersistenceSettings)

	createdProject := r.createConfiguredProject(ctx, project, plan, configuredIcon, true, resp)
	if createdProject == nil {
		return
	}

	if isGit {
		_, err := projects.ConvertToVCS(r.Client, createdProject, "Converting project to use VCS", "", gitSettings)
		if err != nil && len(readProjectTemplateModel(plan.ProjectTemplate).parameterNames()) > 0 && isExistingConfigurationConflict(err) {
			// Octopus connects only an empty project to a repository that already holds a configuration, and the
			// parameter values cannot be taken out again. They are compared with those in the repository below.
			if err := projects.DeleteByID(r.Client, createdProject.SpaceID, createdProject.ID); err != nil {
				resp.Diagnostics.AddError("Error deleting the project that could not be converted", err.Error())
				return
			}
			resp.State.RemoveResource(ctx)

			createdProject = r.createConfiguredProject(ctx, project, plan, configuredIcon, false, resp)
			if createdProject == nil {
				return
			}
			_, err = projects.ConvertToVCS(r.Client, createdProject, "Converting project to use VCS", "", gitSettings)
		}
		if err != nil {
			resp.Diagnostics.AddError("Error converting project to VCS", err.Error())
			// The delete needs the space, which the configuration can leave out
			if err := projects.DeleteByID(r.Client, createdProject.SpaceID, createdProject.ID); err != nil {
				// The state still names the project, so the next apply deletes it
				resp.Diagnostics.AddError("Error deleting the project that could not be converted", err.Error())
				return
			}
			resp.State.RemoveResource(ctx)
			return
		}
	}

	createdDocument, err := getProject(r.Client, plan.SpaceID.ValueString(), createdProject.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading created project", err.Error())
		return
	}
	createdProject = &createdDocument.Project
	preserveGitPassword(createdProject.PersistenceSettings, persistenceSettings)

	flattenedProject, diags := flattenProject(ctx, createdDocument, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	keepPlannedProjectIcon(flattenedProject, plan)
	keepConfiguredLifecycle(flattenedProject, createdDocument.ProjectTemplateDetails, plan.LifecycleID)
	flattenedProject.ProjectTemplate = plan.ProjectTemplate

	flattenedProject.Template, diags = matchTemplatesToConfiguration(ctx, flattenedProject.Template, plan.Template)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Converting to a repository that already holds this project's configuration
	// keeps what the repository says, so the planned settings may still need writing.
	if isGitProject(createdProject) {
		err = r.writeGitDeploymentSettings(ctx, createdProject, plan)
		if err == nil {
			err = writeProjectTemplateValues(r.Client, createdProject, plan.ProjectTemplate, types.ObjectNull(getProjectTemplateAttrTypes()))
		}
	}
	if err == nil {
		err = r.updateStateWithDeploymentSettings(createdProject, flattenedProject, &plan)
	}
	if err != nil {
		// The project exists by now, so it is still recorded in the state below.
		resp.Diagnostics.AddError("Error applying deployment settings to created project", err.Error())
	}

	diags = resp.State.Set(ctx, flattenedProject)
	resp.Diagnostics.Append(diags...)
}

// createConfiguredProject creates a project in the database, together with what has to be there before it is converted to
// version control. It answers nil when something failed, which the diagnostics then describe.
func (r *projectResource) createConfiguredProject(ctx context.Context, project *projects.Project, plan projectResourceModel, icon types.Object, withTemplateValues bool, resp *resource.CreateResponse) *projects.Project {
	document, err := r.createProject(project, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating project", err.Error())
		return nil
	}

	created := &document.Project
	recordCreatedEntity(ctx, resp, created.GetID(), created.SpaceID)

	resp.Diagnostics.Append(checkProjectTemplateApplied(document, plan)...)
	if resp.Diagnostics.HasError() {
		return nil
	}

	// Before the conversion, so that a refused icon leaves nothing in the repository
	if err := writeProjectIcon(r.Client, created.SpaceID, created.GetID(), icon, nil); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("icon"), "Error setting the icon of the created project", err.Error())
		return nil
	}

	// Also before the conversion: a refused value leaves nothing in the repository, and the first commit holds the values.
	if withTemplateValues {
		if err := writeProjectTemplateValues(r.Client, created, plan.ProjectTemplate, types.ObjectNull(getProjectTemplateAttrTypes())); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("project_template"), "Error setting the parameter values of the created project", err.Error())
			return nil
		}
	}
	return created
}

// isExistingConfigurationConflict recognises the refusal to convert a project that is not empty to a repository folder
// that already holds a configuration.
func isExistingConfigurationConflict(err error) bool {
	return err != nil && strings.Contains(err.Error(), "already Octopus configuration in the repository")
}

func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	dropUnconfiguredLegacyBlocks(&state)
	stateProject := expandProject(ctx, state)
	// PersistenceSettings.Password doesn't return from API so this is work around
	persistenceSettings := stateProject.PersistenceSettings

	document, err := getProject(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "project"); err != nil {
			resp.Diagnostics.AddError("Error reading project", err.Error())
		}
		return
	}
	project := &document.Project
	preserveGitPassword(project.PersistenceSettings, persistenceSettings)

	flattenedProject, diags := flattenProject(ctx, document, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	flattenedProject.Template, diags = matchTemplatesToConfiguration(ctx, flattenedProject.Template, state.Template)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	keepConfiguredLifecycle(flattenedProject, document.ProjectTemplateDetails, state.LifecycleID)
	flattenedProject.ProjectTemplate, err = readProjectTemplate(r.Client, document, state)
	if err != nil {
		// Not an error for the same reason as below. The template can also be unshared from the space.
		resp.Diagnostics.AddAttributeWarning(
			path.Root("project_template"),
			"Could not read the parameter values of the project template",
			fmt.Sprintf("The parameter values of project %q were not refreshed, so the state keeps their last known values: %s", project.Name, err),
		)
	}

	if err := r.updateStateWithDeploymentSettings(project, flattenedProject, &state); err != nil {
		// Not an error, because that would also block the plan that repairs it,
		// such as one that selects another default branch.
		keepDeploymentSettings(flattenedProject, state)
		resp.Diagnostics.AddWarning(
			"Could not read the project's deployment settings",
			fmt.Sprintf("The deployment settings of project %q were not refreshed, so the state keeps their last known values: %s", project.Name, err),
		)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, flattenedProject)...)
}

func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan projectResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var configuredIcon types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("icon"), &configuredIcon)...)

	var state projectResourceModel
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(validateProjectTemplate(plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockProject(plan.ID.ValueString())()
	existingDocument, err := getProject(r.Client, plan.SpaceID.ValueString(), plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving project", err.Error())
		return
	}
	existingProject := &existingDocument.Project

	updatedProject := expandProject(ctx, plan)
	updatedProject.ID = existingProject.ID
	updatedProject.Links = existingProject.Links
	if plan.ProjectTags.IsUnknown() {
		// The configuration leaves the tags to Octopus, and a request without them removes them.
		updatedProject.ProjectTags = existingProject.ProjectTags
	}
	updatedProject.ConnectivityPolicy = plannedConnectivityPolicy(ctx, plan, existingProject.ConnectivityPolicy)
	// PersistenceSettings.Password doesn't return from API so this is work around
	persistenceSettings := updatedProject.PersistenceSettings

	if updatedProject.PersistenceSettings != nil && updatedProject.PersistenceSettings.Type() == projects.PersistenceSettingsTypeVersionControlled {
		if existingProject.PersistenceSettings == nil || existingProject.PersistenceSettings.Type() != projects.PersistenceSettingsTypeVersionControlled {
			if err := r.writeProjectTemplateValuesBeforeConversion(existingDocument, plan, state); err != nil {
				resp.Diagnostics.AddAttributeError(path.Root("project_template"), "Error updating the parameter values of the project", err.Error())
				return
			}

			vcsProject, err := projects.ConvertToVCS(r.Client, existingProject, "Converting project to use VCS", "", updatedProject.PersistenceSettings.(projects.GitPersistenceSettings))
			if err != nil {
				resp.Diagnostics.AddError("Error converting project to VCS", err.Error())
				return
			}
			updatedProject.PersistenceSettings = vcsProject.PersistenceSettings
		}
	}

	if updatedProject.AutoCreateRelease == true && updatedProject.ReleaseCreationStrategy == nil {
		// This condition is possible when 'built_in_trigger' resource is used to maintain release creation strategy
		// For this scenario we want to send persisted strategy to the API to avoid an error(missing package for ARC) which practitioner will not be able to escape
		updatedProject.ReleaseCreationStrategy = existingProject.ReleaseCreationStrategy
	}

	// For CaC projects, the server rejects these deployment settings fields on the
	// base project endpoint. Clear them here; they get updated separately via
	// PUT /projects/{id}/{gitRef}/deploymentsettings after the project update.
	// This includes a project that was converted to version control just above.
	wasCaC := isGitProject(existingProject)
	isCaC := wasCaC || isGitProject(updatedProject)
	if isCaC {
		updatedProject.DefaultGuidedFailureMode = "EnvironmentDefault"
		updatedProject.DeploymentChangesTemplate = ""
		updatedProject.ReleaseNotesTemplate = ""
		updatedProject.ConnectivityPolicy = nil
		updatedProject.VersioningStrategy = nil
	}

	// A default-branch change is a pointer update on the Project document. Read
	// the target's DeploymentSettings before updating the Project so a missing or
	// invalid OCL configuration cannot partially persist the new pointer.
	if wasCaC {
		currentBranch, err := gitDefaultBranch(existingProject.PersistenceSettings)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error validating Config as Code default branch",
				fmt.Sprintf("Could not determine the project's current default branch; the project was not updated: %s", err),
			)
			return
		}

		plannedBranch, err := gitDefaultBranch(updatedProject.PersistenceSettings)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error validating Config as Code default branch",
				fmt.Sprintf("Could not determine the planned default branch; the project was not updated: %s", err),
			)
			return
		}

		if currentBranch != plannedBranch {
			if _, err := r.Client.Deployments.GetDeploymentSettings(existingProject, plannedBranch); err != nil {
				resp.Diagnostics.AddError(
					"Error validating Config as Code default branch",
					fmt.Sprintf("Config as Code configuration not found or unreadable on target branch %q; the project was not updated: %s", plannedBranch, err),
				)
				return
			}
		}
	}

	if err := writeProjectIcon(r.Client, existingProject.SpaceID, existingProject.ID, configuredIcon, existingDocument.Icon); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("icon"), "Error updating the icon of the project", err.Error())
		return
	}

	updatedDocument, err := r.updateProject(updatedProject, plan, existingDocument.ProjectTemplateDetails, isCaC)
	if err != nil {
		resp.Diagnostics.AddError("Error updating project", err.Error())
		return
	}
	if details := updatedDocument.ProjectTemplateDetails; details != nil && !details.ManagedChannelsAndLifecycles &&
		plan.LifecycleID.ValueString() != "" && updatedDocument.LifecycleID != plan.LifecycleID.ValueString() {
		// The first update to a version that no longer manages the lifecycles picks one, whatever the request names.
		updatedDocument, err = r.updateProject(updatedProject, plan, details, isCaC)
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("lifecycle_id"), "Error updating the lifecycle of the project", err.Error())
			return
		}
	}
	updatedProject = &updatedDocument.Project
	resp.Diagnostics.Append(checkProjectTemplateApplied(updatedDocument, plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	preserveGitPassword(updatedProject.PersistenceSettings, persistenceSettings)

	if isCaC {
		if err := r.writeGitDeploymentSettings(ctx, updatedProject, plan); err != nil {
			resp.Diagnostics.AddError("Error updating deployment settings for CaC project", err.Error())
			return
		}
	}

	if err := writeProjectTemplateValues(r.Client, updatedProject, plan.ProjectTemplate, state.ProjectTemplate); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("project_template"), "Error updating the parameter values of the project", err.Error())
		return
	}

	flattenedProject, diags := flattenProject(ctx, updatedDocument, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	keepPlannedProjectIcon(flattenedProject, plan)
	keepConfiguredLifecycle(flattenedProject, updatedDocument.ProjectTemplateDetails, plan.LifecycleID)
	flattenedProject.ProjectTemplate = plan.ProjectTemplate

	flattenedProject.Template, diags = matchTemplatesToConfiguration(ctx, flattenedProject.Template, plan.Template)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.updateStateWithDeploymentSettings(updatedProject, flattenedProject, &plan); err != nil {
		resp.Diagnostics.AddError("Error reading updated project", err.Error())
		return
	}

	diags = resp.State.Set(ctx, flattenedProject)
	resp.Diagnostics.Append(diags...)
}

func caCDeploymentSettingsChanged(plan, state projectResourceModel) bool {
	return !plan.DefaultGuidedFailureMode.Equal(state.DefaultGuidedFailureMode) ||
		!plan.DefaultToSkipIfAlreadyInstalled.Equal(state.DefaultToSkipIfAlreadyInstalled) ||
		!plan.DeploymentChangesTemplate.Equal(state.DeploymentChangesTemplate) ||
		!plan.ReleaseNotesTemplate.Equal(state.ReleaseNotesTemplate) ||
		!plan.ConnectivityPolicy.Equal(state.ConnectivityPolicy) ||
		!plan.AllowDeploymentsToNoTargets.Equal(state.AllowDeploymentsToNoTargets) ||
		!plan.VersioningStrategy.Equal(state.VersioningStrategy)
}

func gitDefaultBranch(settings projects.PersistenceSettings) (string, error) {
	gitSettings, ok := settings.(projects.GitPersistenceSettings)
	if !ok {
		return "", fmt.Errorf("expected Git persistence settings, got %T", settings)
	}

	branch := gitSettings.DefaultBranch()
	if branch == "" {
		return "", fmt.Errorf("Git persistence settings do not specify a default branch")
	}

	return branch, nil
}

func preserveGitPassword(remote, configured projects.PersistenceSettings) {
	remoteGit, remoteIsGit := remote.(projects.GitPersistenceSettings)
	configuredGit, configuredIsGit := configured.(projects.GitPersistenceSettings)
	if !remoteIsGit || !configuredIsGit {
		return
	}

	remoteCredential, remoteIsUsernamePassword := remoteGit.Credential().(*credentials.UsernamePassword)
	configuredCredential, configuredIsUsernamePassword := configuredGit.Credential().(*credentials.UsernamePassword)
	if !remoteIsUsernamePassword || !configuredIsUsernamePassword || configuredCredential.Password == nil {
		return
	}

	remoteCredential.Password = configuredCredential.Password
	remoteGit.SetCredential(remoteCredential)
}

func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := deleteProjectWithPublishAttemptGrace(ctx, r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting project", err.Error())
		return
	}

	resp.State.RemoveResource(ctx)
}

// publishAttemptForeignKey is the foreign key between a project and the record
// Octopus keeps of each feature flag manifest publish. Octopus writes that record
// from an asynchronous handler in a unit of work of its own, so a publish set off
// by deleting a feature flag can commit after the project delete has already
// collected the rows it must cascade, and the delete then aborts on this key.
const publishAttemptForeignKey = "FK_FeatureFlagPublishAttempt_ProjectId"

const (
	publishAttemptGraceRetries = 5
	publishAttemptGraceDelay   = time.Second
)

// deleteProjectWithPublishAttemptGrace retries a delete that raced that writer, or
// another delete for a document that refers to both, such as a deployment freeze.
// Retrying converges: by the next attempt the record is either present, in which
// case the delete cascades it along with everything else, or it was rejected
// because the project is already gone. Anything else is returned untouched.
func deleteProjectWithPublishAttemptGrace(ctx context.Context, client newclient.Client, spaceID string, projectID string) error {
	for attempt := 0; ; attempt++ {
		err := projects.DeleteByID(client, spaceID, projectID)
		if err == nil || !isRetryableProjectDelete(err) || attempt == publishAttemptGraceRetries {
			return err
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(publishAttemptGraceDelay):
		}
	}
}

func isRetryableProjectDelete(err error) bool {
	return isPublishAttemptForeignKeyConflict(err) || errors.IsRetryableDeleteFailure(err)
}

func isPublishAttemptForeignKeyConflict(err error) bool {
	return strings.Contains(err.Error(), publishAttemptForeignKey)
}

func (*projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "ProjectId", "Projects-1")
}

func (r *projectResource) updateStateWithDeploymentSettings(project *projects.Project, newState *projectResourceModel, originalState *projectResourceModel) error {
	settings, err := r.readDeploymentSettings(project)
	if err != nil {
		return err
	}

	applyDeploymentSettings(settings, newState, originalState)
	return nil
}
