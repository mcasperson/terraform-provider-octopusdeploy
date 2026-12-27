package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// gitTriggerProcessAction is an action of a project's deployment process, with
// what the sources of a Git trigger can refer to. Octopus only considers an
// action at runtime when it is enabled and runs in the trigger's channel, so a
// trigger that watches a disabled action, an action restricted to other
// channels, or a git dependency the action no longer has is stored but never
// fires.
type gitTriggerProcessAction struct {
	Name            string                    `json:"Name"`
	Slug            string                    `json:"Slug"`
	IsDisabled      bool                      `json:"IsDisabled"`
	Channels        []string                  `json:"Channels"`
	GitDependencies []gitTriggerGitDependency `json:"GitDependencies"`
	Properties      gitTriggerProperties      `json:"Properties"`
}

type gitTriggerGitDependency struct {
	Name string `json:"Name"`
}

// gitTriggerProperties is the property map of an action. A property Octopus
// answers as anything other than a string is dropped rather than failing the
// whole document, because the guards only read the few string properties that
// decide whether a step uses the project's repository.
type gitTriggerProperties map[string]string

func (p *gitTriggerProperties) UnmarshalJSON(data []byte) error {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	// The decoder hands the field over as it is, and a map field arrives nil;
	// assigning to a nil map panics.
	if *p == nil {
		*p = gitTriggerProperties{}
	}
	for key, value := range raw {
		var text string
		if err := json.Unmarshal(value, &text); err == nil {
			(*p)[key] = text
		}
	}
	return nil
}

// resolvedProcessActions answers the actions of a project's deployment process
// with the process templates expanded - the same view Octopus validates a Git
// trigger's sources against when the trigger is written, and the same view the
// trigger's runtime loader reads - or nil when they cannot be read. A failure
// is not an error: the trigger is already stored, and a warning is only an
// advisory. A version controlled project is read from its default branch, and
// the route without a git reference refuses one, so the branch is part of the
// route.
func (r *gitTriggerResource) resolvedProcessActions(spaceID string, project *projects.Project) []gitTriggerProcessAction {
	if project == nil {
		return nil
	}

	template := "/api/{spaceId}/projects/{id}/deploymentprocesses/resolved"
	params := map[string]any{"spaceId": spaceID, "id": project.ID}
	if project.PersistenceSettings != nil && project.PersistenceSettings.Type() == projects.PersistenceSettingsTypeVersionControlled {
		gitSettings, ok := project.PersistenceSettings.(projects.GitPersistenceSettings)
		if !ok {
			return nil
		}
		branch := gitSettings.DefaultBranch()
		if branch == "" {
			return nil
		}
		template = "/api/{spaceId}/projects/{id}/{gitRef}/deploymentprocesses/resolved"
		params["gitRef"] = branch
	}

	address, err := r.Client.URITemplateCache().Expand(template, params)
	if err != nil {
		return nil
	}
	document, err := newclient.Get[struct {
		Steps []struct {
			Actions []gitTriggerProcessAction `json:"Actions"`
		}
	}](r.Client.HttpSession(), address)
	if err != nil {
		return nil
	}

	// A non-nil slice even when no step was answered, so a read that succeeded
	// with an empty process is distinguishable from a read that failed.
	actions := make([]gitTriggerProcessAction, 0)
	for _, step := range document.Steps {
		actions = append(actions, step.Actions...)
	}
	return actions
}

// warnAboutGitTriggerSources reports the sources of a trigger that Octopus
// stores but never acts on, so the user learns before a release is expected
// that none will be created. Octopus checks a source only for the existence of
// its step and git dependency when the trigger is written, and only logs a
// warning when the trigger runs, so nothing else surfaces these shapes.
func (r *gitTriggerResource) warnAboutGitTriggerSources(data *schemas.GitTriggerResourceModel, diags *diag.Diagnostics) {
	sources := convertListToGitTriggerSources(data.Sources)
	if len(sources) == 0 {
		diags.AddWarning("The trigger never fires",
			"The trigger watches no deployment actions, so it never fires. Add a source naming a step of the project's deployment process and one of its git dependencies.")
		return
	}

	spaceID := data.SpaceId.ValueString()
	if spaceID == "" {
		spaceID = r.Client.GetSpaceID()
	}
	project, err := projects.GetByID(r.Client, spaceID, data.ProjectId.ValueString())
	if err != nil {
		// The process cannot be read either; say nothing rather than guess.
		return
	}
	actions := r.resolvedProcessActions(spaceID, project)
	if actions == nil {
		return
	}

	// The channel name is only needed when a step restricts itself to channels.
	channelID := data.ChannelId.ValueString()
	channelName := ""
	for i := range actions {
		if len(actions[i].Channels) > 0 {
			channelName = gitTriggerChannelName(r.Client, spaceID, channelID)
			break
		}
	}

	versionControlled := project.PersistenceSettings != nil &&
		project.PersistenceSettings.Type() == projects.PersistenceSettingsTypeVersionControlled
	for _, source := range sources {
		if problem := gitTriggerSourceProblem(actions, versionControlled, channelID, channelName, source); problem != "" {
			diags.AddWarning("The trigger never fires", problem)
		}
	}
}

func gitTriggerSourceProblem(actions []gitTriggerProcessAction, versionControlled bool, channelID, channelName string, source filters.GitTriggerSource) string {
	slug := source.DeploymentActionSlug

	// Octopus finds the step by its slug with a case-sensitive comparison, so
	// a slug in another case is not found.
	var found *gitTriggerProcessAction
	for i := range actions {
		if actions[i].Slug == slug {
			found = &actions[i]
			break
		}
	}
	if found == nil {
		return fmt.Sprintf("The deployment process has no step with the slug %q, and the match is case-sensitive, so the trigger never watches it. Octopus refuses a later change to this trigger until the step exists again.", slug)
	}

	if found.IsDisabled {
		return fmt.Sprintf("The step %q (slug %q) is disabled, and Octopus only considers enabled steps when the trigger runs, so the trigger never fires. Enable the step.", found.Name, slug)
	}

	if len(found.Channels) > 0 && !gitTriggerChannelApplies(found.Channels, channelID, channelName) {
		return fmt.Sprintf("The step %q (slug %q) only runs in the channels %s, not the trigger's channel, so the trigger never fires. Remove the channel restriction from the step, or point the trigger at one of those channels.", found.Name, slug, strings.Join(found.Channels, ", "))
	}

	if source.GitDependencyName == "" {
		// An empty dependency name is honoured only for a step that takes its
		// files from the project's repository, and only when the project has
		// one.
		if !gitTriggerActionUsesProjectRepository(found.Properties) {
			return fmt.Sprintf("The git dependency name is empty, which Octopus honours only for a step that uses the project's repository, and the step %q (slug %q) does not, so the trigger never fires. Name one of the step's git dependencies.", found.Name, slug)
		}
		if !versionControlled {
			return "The git dependency name is empty, so the trigger watches the project's repository, but the project is not version controlled and has no repository, so the trigger never fires. Version-control the project, or name one of the step's git dependencies."
		}
		return ""
	}

	// Octopus matches the dependency name with a case-sensitive comparison.
	for _, dependency := range found.GitDependencies {
		if dependency.Name == source.GitDependencyName {
			return ""
		}
	}
	return fmt.Sprintf("The step %q (slug %q) has no git dependency named %q, and the match is case-sensitive, so the trigger never watches it. Octopus refuses a later change to this trigger until the step has that dependency again.", found.Name, slug, source.GitDependencyName)
}

// gitTriggerActionUsesProjectRepository reports whether a step takes its files
// from the project's repository, which is
// DeploymentAction.IsProjectRepositoryGitResourceAction: the step is a script,
// AWS or ARM step whose template source is a git repository, and its git
// repository source is the project.
func gitTriggerActionUsesProjectRepository(properties gitTriggerProperties) bool {
	if properties["Octopus.Action.GitRepository.Source"] != "Project" {
		return false
	}
	return properties["Octopus.Action.Script.ScriptSource"] == "GitRepository" ||
		properties["Octopus.Action.Aws.TemplateSource"] == "GitRepository" ||
		properties["Octopus.Action.Azure.TemplateSource"] == "GitRepository"
}

// gitTriggerChannelName answers the name of the trigger's channel, or "" when
// it cannot be read. Octopus matches a step's channels by ID or by name, so
// the name is needed to tell whether the trigger's channel is one of them.
func gitTriggerChannelName(client *client.Client, spaceID, channelID string) string {
	address, err := client.URITemplateCache().Expand("/api/{spaceId}/channels/{id}", map[string]any{"spaceId": spaceID, "id": channelID})
	if err != nil {
		return ""
	}
	channel, err := newclient.Get[struct {
		Name string `json:"Name"`
	}](client.HttpSession(), address)
	if err != nil {
		return ""
	}
	return channel.Name
}

// gitTriggerChannelApplies reports whether the trigger's channel is one of the
// channels a step is restricted to. Octopus compares each entry with the
// channel's ID or name, ignoring case.
func gitTriggerChannelApplies(channels []string, channelID, channelName string) bool {
	for _, held := range channels {
		if strings.EqualFold(held, channelID) {
			return true
		}
		if channelName != "" && strings.EqualFold(held, channelName) {
			return true
		}
	}
	return false
}