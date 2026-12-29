package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const projectUpdateTemplate = "/api/{spaceId}/projects{/id}"

// ModifyPlan marks the deployment settings the configuration leaves out as
// unknown when the project is about to read them from somewhere else. A version
// controlled project keeps its deployment settings in the repository, so another
// default branch, base path or repository can hold other values, and the values
// in the state say nothing about them.
func (r *projectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan, state projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planDiscreteChannelRelease(config, &plan)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("discrete_channel_release"), plan.DiscreteChannelRelease)...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("is_discrete_channel_release"), plan.IsDiscreteChannelRelease)...)

	if req.State.Raw.IsNull() {
		return
	}
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.planProjectTemplate(ctx, config, &plan, state, resp)
	if resp.Diagnostics.HasError() {
		return
	}

	if !deploymentSettingsLocationChanged(plan, state) {
		return
	}

	if config.DefaultGuidedFailureMode.IsNull() {
		plan.DefaultGuidedFailureMode = types.StringUnknown()
	}
	if config.DefaultToSkipIfAlreadyInstalled.IsNull() {
		plan.DefaultToSkipIfAlreadyInstalled = types.BoolUnknown()
	}
	if config.DeploymentChangesTemplate.IsNull() {
		plan.DeploymentChangesTemplate = types.StringUnknown()
	}
	if config.ReleaseNotesTemplate.IsNull() {
		plan.ReleaseNotesTemplate = types.StringUnknown()
	}
	if config.IsVersionControlled.IsNull() && !state.IsVersionControlled.ValueBool() {
		// The project is being converted to version control.
		plan.IsVersionControlled = types.BoolUnknown()
	}

	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// deploymentSettingsLocationChanged reports whether the plan moves the project's
// deployment settings: into a repository, or to another place in one. Changing
// only how Octopus authenticates with the repository does not move them.
func deploymentSettingsLocationChanged(plan, state projectResourceModel) bool {
	planned := gitPersistenceAttributes(plan)
	if planned == nil {
		return false
	}

	current := gitPersistenceAttributes(state)
	if current == nil {
		return true
	}

	for _, name := range []string{"url", "base_path", "default_branch"} {
		if !planned[name].Equal(current[name]) {
			return true
		}
	}
	return false
}

func gitPersistenceAttributes(model projectResourceModel) map[string]attr.Value {
	for _, block := range []types.List{
		model.GitLibraryPersistenceSettings,
		model.GitUsernamePasswordPersistenceSettings,
		model.GitAnonymousPersistenceSettings,
		model.GitGitHubAppPersistenceSettings,
	} {
		if elements := block.Elements(); len(elements) > 0 {
			if settings, ok := elements[0].(types.Object); ok {
				return settings.Attributes()
			}
		}
	}
	return nil
}

// projectUpdateRequest sends the two templates even when they are empty. Octopus
// keeps the stored template when a request leaves it out, and the client library
// leaves out an empty one, so without this a template could never be cleared.
// The lifecycle is null instead of empty when the project template decides it.
type projectUpdateRequest struct {
	*projects.Project
	DeploymentChangesTemplate *string `json:"DeploymentChangesTemplate,omitempty"`
	ReleaseNotesTemplate      *string `json:"ReleaseNotesTemplate,omitempty"`
	LifecycleID               *string `json:"LifecycleId"`

	// Octopus keeps the project template when a request leaves it out.
	ProjectTemplateDetails *projectTemplateDetails `json:"ProjectTemplateDetails,omitempty"`
}

func newProjectUpdateRequest(project *projects.Project, plan projectResourceModel, isGit bool) projectUpdateRequest {
	request := projectUpdateRequest{Project: project}
	if project.LifecycleID != "" {
		request.LifecycleID = &project.LifecycleID
	}
	if isGit {
		// Octopus refuses any template here for a version controlled project.
		return request
	}
	request.DeploymentChangesTemplate = knownStringPointer(plan.DeploymentChangesTemplate)
	request.ReleaseNotesTemplate = knownStringPointer(plan.ReleaseNotesTemplate)
	return request
}

func knownStringPointer(value types.String) *string {
	if value.IsUnknown() {
		return nil
	}
	return value.ValueStringPointer()
}

// createProject leaves out the persistence settings, which Octopus only accepts for a project that exists.
func (r *projectResource) createProject(project *projects.Project, plan projectResourceModel) (*projectDocument, error) {
	project.PersistenceSettings = nil
	request := newProjectUpdateRequest(project, plan, false)
	request.ProjectTemplateDetails = expandProjectTemplateDetails(plan.ProjectTemplate)
	return newclient.Add[projectDocument](r.Client, projectUpdateTemplate, project.SpaceID, request)
}

// updateProject names the project template only when the plan changes it, because Octopus looks the version up again and
// refuses the update when it is no longer there.
func (r *projectResource) updateProject(project *projects.Project, plan projectResourceModel, held *projectTemplateDetails, isGit bool) (*projectDocument, error) {
	project.Links = nil
	request := newProjectUpdateRequest(project, plan, isGit)
	if planned := expandProjectTemplateDetails(plan.ProjectTemplate); planned != nil {
		// ModifyPlan and the read ignore the case of the slug, but Octopus does not always, so a slug that only differs
		// in case is not a change and must not be sent.
		if held != nil && strings.EqualFold(planned.Slug, held.Slug) {
			planned.Slug = held.Slug
		}
		if held == nil || planned.Slug != held.Slug || planned.VersionMask != held.VersionMask {
			request.ProjectTemplateDetails = planned
		}
	}
	return newclient.Update[projectDocument](r.Client, projectUpdateTemplate, project.SpaceID, project.ID, request)
}

func isGitProject(project *projects.Project) bool {
	return project.IsVersionControlled ||
		(project.PersistenceSettings != nil && project.PersistenceSettings.Type() == projects.PersistenceSettingsTypeVersionControlled)
}

func (r *projectResource) readDeploymentSettings(project *projects.Project) (*deployments.DeploymentSettings, error) {
	var gitRef string
	if isGitProject(project) {
		if gitSettings, ok := project.PersistenceSettings.(projects.GitPersistenceSettings); ok {
			gitRef = gitSettings.DefaultBranch()
		}
		if gitRef == "" {
			gitRef = "main"
		}
	}

	settings, err := r.Client.Deployments.GetDeploymentSettings(project, gitRef)
	if err != nil {
		return nil, fmt.Errorf("error reading deployment settings: %w", err)
	}
	return settings, nil
}

// applyDeploymentSettings copies the deployment settings Octopus holds into
// target. The blocks are only filled when the reference model has them.
func applyDeploymentSettings(settings *deployments.DeploymentSettings, target *projectResourceModel, reference *projectResourceModel) {
	if settings.ConnectivityPolicy != nil && !reference.ConnectivityPolicy.IsNull() {
		target.ConnectivityPolicy = flattenConnectivityPolicy(settings.ConnectivityPolicy)
	}
	if settings.ConnectivityPolicy != nil && !reference.AllowDeploymentsToNoTargets.IsNull() {
		target.AllowDeploymentsToNoTargets = types.BoolValue(settings.ConnectivityPolicy.AllowDeploymentsToNoTargets)
	}
	target.DefaultGuidedFailureMode = types.StringValue(string(settings.DefaultGuidedFailureMode))
	target.DefaultToSkipIfAlreadyInstalled = types.BoolValue(settings.DefaultToSkipIfAlreadyInstalled)
	target.DeploymentChangesTemplate = types.StringValue(settings.DeploymentChangesTemplate)
	target.ReleaseNotesTemplate = types.StringValue(settings.ReleaseNotesTemplate)
	if settings.VersioningStrategy != nil && !reference.VersioningStrategy.IsNull() {
		target.VersioningStrategy = flattenVersioningStrategy(settings.VersioningStrategy)
	}
}

// keepDeploymentSettings carries the deployment settings of the prior state over
// to target, for a refresh that could not read them.
func keepDeploymentSettings(target *projectResourceModel, prior projectResourceModel) {
	if !prior.ConnectivityPolicy.IsNull() {
		target.ConnectivityPolicy = prior.ConnectivityPolicy
	}
	if !prior.DefaultGuidedFailureMode.IsNull() {
		target.DefaultGuidedFailureMode = prior.DefaultGuidedFailureMode
	}
	if !prior.DefaultToSkipIfAlreadyInstalled.IsNull() {
		target.DefaultToSkipIfAlreadyInstalled = prior.DefaultToSkipIfAlreadyInstalled
	}
	if !prior.DeploymentChangesTemplate.IsNull() {
		target.DeploymentChangesTemplate = prior.DeploymentChangesTemplate
	}
	if !prior.ReleaseNotesTemplate.IsNull() {
		target.ReleaseNotesTemplate = prior.ReleaseNotesTemplate
	}
	if !prior.VersioningStrategy.IsNull() {
		target.VersioningStrategy = prior.VersioningStrategy
	}
}

// resolveDeploymentSettings replaces the planned values that are not known, which
// the configuration leaves to Octopus, with the ones Octopus holds.
func resolveDeploymentSettings(plan, held projectResourceModel) projectResourceModel {
	if plan.DefaultGuidedFailureMode.IsUnknown() {
		plan.DefaultGuidedFailureMode = held.DefaultGuidedFailureMode
	}
	if plan.DefaultToSkipIfAlreadyInstalled.IsUnknown() {
		plan.DefaultToSkipIfAlreadyInstalled = held.DefaultToSkipIfAlreadyInstalled
	}
	if plan.DeploymentChangesTemplate.IsUnknown() {
		plan.DeploymentChangesTemplate = held.DeploymentChangesTemplate
	}
	if plan.ReleaseNotesTemplate.IsUnknown() {
		plan.ReleaseNotesTemplate = held.ReleaseNotesTemplate
	}
	return plan
}

// writeGitDeploymentSettings brings the deployment settings on the project's
// default branch in line with the plan. It compares the plan with the branch, not
// with the state, because the state can describe another branch. A branch that
// already holds the planned values is not written to, so a protected branch can
// still be selected and an unrelated change makes no commit.
func (r *projectResource) writeGitDeploymentSettings(ctx context.Context, project *projects.Project, plan projectResourceModel) error {
	existing, err := r.readDeploymentSettings(project)
	if err != nil {
		return err
	}

	held := plan
	applyDeploymentSettings(existing, &held, &plan)
	plan = resolveDeploymentSettings(plan, held)
	if !caCDeploymentSettingsChanged(plan, held) {
		return nil
	}

	// The endpoint resets every setting the request leaves out, and the client
	// library does not model all of them, so change the document Octopus answers.
	path := existing.Links["Self"]
	document, err := newclient.Get[map[string]json.RawMessage](r.Client.HttpSession(), path)
	if err != nil {
		return fmt.Errorf("error reading deployment settings: %w", err)
	}

	changes := map[string]any{
		"DefaultGuidedFailureMode":        plan.DefaultGuidedFailureMode.ValueString(),
		"DefaultToSkipIfAlreadyInstalled": plan.DefaultToSkipIfAlreadyInstalled.ValueBool(),
		"DeploymentChangesTemplate":       nil,
		"ReleaseNotesTemplate":            nil,
	}
	// Null clears a template on this endpoint, and unlike an empty string it does
	// not leave an empty attribute behind in the repository.
	if template := plan.DeploymentChangesTemplate.ValueString(); template != "" {
		changes["DeploymentChangesTemplate"] = template
	}
	if template := plan.ReleaseNotesTemplate.ValueString(); template != "" {
		changes["ReleaseNotesTemplate"] = template
	}
	// Only overwrite complex blocks when present in the plan; when absent,
	// preserve whatever the server already has.
	if policy := plannedConnectivityPolicy(ctx, plan, existing.ConnectivityPolicy); policy != nil {
		changes["ConnectivityPolicy"] = policy
	}
	if strategy := expandVersioningStrategy(ctx, plan.VersioningStrategy); strategy != nil {
		changes["VersioningStrategy"] = strategy
	}

	body := make(map[string]any, len(*document))
	for name, value := range *document {
		body[name] = value
	}
	for name, value := range changes {
		body[name] = value
	}

	if _, err := newclient.Put[deployments.DeploymentSettings](r.Client.HttpSession(), path, body); err != nil {
		return fmt.Errorf("error updating deployment settings: %w", err)
	}
	return nil
}
