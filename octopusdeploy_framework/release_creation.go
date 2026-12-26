package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
)

// This file holds what the resources share that write the Automatic Release Creation setting of a project.

// lockProject makes the resources of this run that read a project and write it back wait for each other. Octopus does
// not check the version of a project, so of two writes that overlap, the last one undoes the other.
func lockProject(projectID string) (unlock func()) {
	key := "project:" + strings.ToLower(projectID)
	internal.KeyedMutex.Lock(key)
	return func() { internal.KeyedMutex.Unlock(key) }
}

// releaseCreationSettings are the settings that one resource gives a project.
type releaseCreationSettings struct {
	channel, action, reference string
}

func releaseCreationSettingsOf(strategy *projects.ReleaseCreationStrategy) releaseCreationSettings {
	settings := releaseCreationSettings{channel: strategy.ChannelID}
	if watched := strategy.ReleaseCreationPackage; watched != nil {
		settings.action, settings.reference = watched.DeploymentAction, watched.PackageReference
	}
	return settings
}

// claimReleaseCreation refuses two resources that give one project different settings, because a project holds only one.
func (c *Config) claimReleaseCreation(projectID string, settings releaseCreationSettings) error {
	settings.channel = strings.ToLower(settings.channel)
	if claimed, found := c.releaseCreationClaims.LoadOrStore(strings.ToLower(projectID), settings); found && claimed != settings {
		return fmt.Errorf("another resource gives project %s different settings for Automatic Release Creation. A project has only one built-in trigger, so manage it with one resource", projectID)
	}
	return nil
}

// releaseCreationWasWritten tells a destroy to leave the setting alone. Terraform does not order the create and the
// destroy of a renamed resource, so the destroy can come last and would switch off the trigger that was just written.
func (c *Config) releaseCreationWasWritten(projectID string) bool {
	written, found := c.releaseCreationWrites.Load(strings.ToLower(projectID))
	return found && written.(bool)
}

// releaseCreationWasCleared reports whether a destroy of this run switched the setting off.
func (c *Config) releaseCreationWasCleared(projectID string) bool {
	written, found := c.releaseCreationWrites.Load(strings.ToLower(projectID))
	return found && !written.(bool)
}

func (c *Config) recordReleaseCreationWrite(projectID string, enabled bool) {
	c.releaseCreationWrites.Store(strings.ToLower(projectID), enabled)
}

// projectFields is a project with every field Octopus answered. The client library does not know all of them, and
// Octopus resets some that a request leaves out, such as the edition of PowerShell.
type projectFields struct {
	projects.Project
	fields map[string]json.RawMessage
}

func (p *projectFields) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &p.Project); err != nil {
		return err
	}
	return json.Unmarshal(data, &p.fields)
}

func getProjectFields(client newclient.Client, spaceID, projectID string) (*projectFields, error) {
	return newclient.GetByID[projectFields](client, projectQueryTemplate, spaceID, projectID)
}

// releaseCreationRequest changes only the setting for Automatic Release Creation. A nil strategy switches it off.
func releaseCreationRequest(project *projectFields, strategy *projects.ReleaseCreationStrategy) map[string]any {
	request := make(map[string]any, len(project.fields))
	for name, value := range project.fields {
		request[name] = value
	}
	// Octopus keeps these when a request leaves them out, so a change somebody else makes at the same time survives.
	for _, name := range []string{
		"Links", "Icon", "PersistenceSettings", "ProjectTemplateDetails",
		"VersioningStrategy", "ProjectConnectivityPolicy", "ReleaseNotesTemplate", "DeploymentChangesTemplate",
		"DefaultGuidedFailureMode", "DefaultToSkipIfAlreadyInstalled", "ForcePackageDownload",
	} {
		delete(request, name)
	}
	request["AutoCreateRelease"] = strategy != nil
	request["ReleaseCreationStrategy"] = strategy
	return request
}

func writeReleaseCreation(client newclient.Client, spaceID string, project *projectFields, strategy *projects.ReleaseCreationStrategy) (*projects.Project, error) {
	return newclient.Update[projects.Project](client, projectQueryTemplate, spaceID, project.ID, releaseCreationRequest(project, strategy))
}

// watchedAction is an action of a deployment process, with what a built-in trigger can refer to.
type watchedAction struct {
	ID         string `json:"Id"`
	Name       string `json:"Name"`
	IsDisabled bool   `json:"IsDisabled"`
	Packages   []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	} `json:"Packages"`
}

// findWatchedAction answers nil when the action can't be found. Octopus does not need permission to view the process for
// a write to the project, so a failure is not an error. Octopus refuses the setting for version controlled projects.
func findWatchedAction(client newclient.Client, spaceID string, project *projects.Project, nameOrID string) *watchedAction {
	path, err := client.URITemplateCache().Expand("/api/{spaceId}/projects/{id}/deploymentprocesses", map[string]any{"spaceId": spaceID, "id": project.ID})
	if err != nil {
		return nil
	}
	process, err := newclient.Get[struct {
		Steps []struct{ Actions []*watchedAction }
	}](client.HttpSession(), path)
	if err != nil {
		return nil
	}
	for _, step := range process.Steps {
		for _, action := range step.Actions {
			if action != nil && (action.ID == nameOrID || action.Name == nameOrID) {
				return action
			}
		}
	}
	return nil
}
