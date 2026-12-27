package octopusdeploy

import (
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
)

// feedTriggerPackageReference is a package a step consumes. Its Name is empty
// for the step's primary package.
type feedTriggerPackageReference struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// feedTriggerProcessAction is an action of a project's deployment process, with
// what an external feed create release trigger can refer to. Octopus only
// considers an action at runtime when it is enabled and runs in the trigger's
// channel, so a trigger that watches a disabled action, an action restricted to
// other channels, or a package reference the action no longer has is stored but
// never creates a release.
type feedTriggerProcessAction struct {
	Name       string                        `json:"Name"`
	Slug       string                        `json:"Slug"`
	IsDisabled bool                          `json:"IsDisabled"`
	Channels   []string                      `json:"Channels"`
	Packages   []feedTriggerPackageReference `json:"Packages"`
}

// feedTriggerProcessActions answers the actions of a project's deployment
// process, or nil when they cannot be read. A failure is not an error: the
// trigger is already stored, and a warning is only an advisory. A version
// controlled project is read from its default branch, which is the same process
// the trigger uses at runtime.
func feedTriggerProcessActions(client *client.Client, spaceID, projectID string) []feedTriggerProcessAction {
	address, err := client.URITemplateCache().Expand("/api/{spaceId}/projects/{id}/deploymentprocesses", map[string]any{"spaceId": spaceID, "id": projectID})
	if err != nil {
		return nil
	}
	document, err := newclient.Get[struct {
		Steps []struct {
			Actions []feedTriggerProcessAction `json:"Actions"`
		}
	}](client.HttpSession(), address)
	if err != nil {
		return nil
	}
	var found []feedTriggerProcessAction
	for _, step := range document.Steps {
		found = append(found, step.Actions...)
	}
	return found
}

// feedTriggerChannelName answers the name of the trigger's channel, or "" when
// it cannot be read. Octopus matches a step's channels by ID or by name, so the
// name is needed to tell whether the trigger's channel is one of them.
func feedTriggerChannelName(client *client.Client, spaceID, channelID string) string {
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

// warnAboutFeedTriggerPackages reports the watched packages of a trigger that
// Octopus stores but never acts on, so that the user learns before a release is
// expected that none will be created. Octopus accepts all of these shapes and
// only logs a warning when the trigger runs, so nothing else surfaces them.
func warnAboutFeedTriggerPackages(client *client.Client, projectTrigger *triggers.ProjectTrigger) diag.Diagnostics {
	filter, ok := projectTrigger.Filter.(*filters.FeedTriggerFilter)
	if !ok {
		return nil
	}
	channelID := ""
	if action, ok := projectTrigger.Action.(*actions.CreateReleaseAction); ok {
		channelID = action.ChannelID
	}

	var diags diag.Diagnostics
	for _, problem := range feedTriggerPackageProblems(client, projectTrigger.SpaceID, projectTrigger.ProjectID, channelID, filter.Packages) {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The trigger never creates a release",
			Detail:   problem,
		})
	}
	return diags
}

func feedTriggerPackageProblems(client *client.Client, spaceID, projectID, channelID string, watched []packages.DeploymentActionSlugPackage) []string {
	if len(watched) == 0 {
		return []string{"The trigger watches no packages, so it never creates a release. Add a package block naming a step and its package reference, or a primary_package block."}
	}

	actions := feedTriggerProcessActions(client, spaceID, projectID)
	if actions == nil {
		// The process could not be read; say nothing rather than guess.
		return nil
	}

	// The channel name is only needed when a step restricts itself to channels.
	channelName := ""
	for _, action := range actions {
		if len(action.Channels) > 0 {
			channelName = feedTriggerChannelName(client, spaceID, channelID)
			break
		}
	}

	var problems []string
	for _, entry := range watched {
		if problem := feedTriggerPackageProblem(actions, channelID, channelName, entry); problem != "" {
			problems = append(problems, problem)
		}
	}
	return problems
}

func feedTriggerPackageProblem(actions []feedTriggerProcessAction, channelID, channelName string, watched packages.DeploymentActionSlugPackage) string {
	slug := watched.DeploymentActionSlug
	reference := watched.PackageReference

	// Octopus finds the step by its slug with a case-sensitive comparison
	// (DeploymentAction.Slug == slug), so a slug in another case is not found.
	var found *feedTriggerProcessAction
	for i := range actions {
		if actions[i].Slug == slug {
			found = &actions[i]
			break
		}
	}
	if found == nil {
		return fmt.Sprintf("The deployment process has no step with the slug %q, and the match is case-sensitive, so the trigger never watches a package for it. Octopus refuses a later change to this trigger until the step exists again.", slug)
	}

	if found.IsDisabled {
		return fmt.Sprintf("The step %q (slug %q) is disabled, and Octopus only considers enabled steps when the trigger runs, so the trigger never creates a release for the package it watches. Enable the step.", found.Name, slug)
	}

	if len(found.Channels) > 0 && !feedTriggerChannelApplies(found.Channels, channelID, channelName) {
		return fmt.Sprintf("The step %q (slug %q) only runs in the channels %s, not the trigger's channel, so the trigger never creates a release for the package it watches. Remove the channel restriction from the step, or point the trigger at one of those channels.", found.Name, slug, strings.Join(found.Channels, ", "))
	}

	// The step is enabled and runs in the trigger's channel, so only the package
	// reference can still be wrong.
	if reference == "" {
		for _, held := range found.Packages {
			if held.Name == "" {
				return "" // the primary package is there
			}
		}
		return fmt.Sprintf("The step %q (slug %q) has no primary package, so the trigger watches no package and never creates a release. Give the step a primary package, or watch a named package with a package block.", found.Name, slug)
	}

	for _, held := range found.Packages {
		if strings.EqualFold(held.Name, reference) || strings.EqualFold(held.ID, reference) {
			return ""
		}
	}
	return fmt.Sprintf("The step %q (slug %q) has no package reference %q; Octopus matches a reference by its name or ID, ignoring case. The trigger never watches it, and Octopus refuses a later change to this trigger until the step has that package again.", found.Name, slug, reference)
}

// feedTriggerChannelApplies reports whether the trigger's channel is one of the
// channels a step is restricted to. Octopus compares each entry with the
// channel's ID or name, ignoring case.
func feedTriggerChannelApplies(channels []string, channelID, channelName string) bool {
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
