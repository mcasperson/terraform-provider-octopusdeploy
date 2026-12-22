package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/stretchr/testify/require"
)

// newTestProjectTrigger builds a trigger document the way the SDK decodes one,
// with the action and filter of the kind under test.
func newTestProjectTrigger(id string, name string, action actions.ITriggerAction, filter filters.ITriggerFilter) *triggers.ProjectTrigger {
	trigger := &triggers.ProjectTrigger{
		Action:      action,
		Description: "a description",
		Filter:      filter,
		IsDisabled:  false,
		Name:        name,
		ProjectID:   "Projects-1",
		SpaceID:     "Spaces-1",
		Resource:    *resources.NewResource(),
	}
	trigger.ID = id

	return trigger
}

func TestProjectTriggerKindSeparatesTheKindsByFilter(t *testing.T) {
	git := newTestProjectTrigger("ProjectTriggers-1", "git", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	feed := newTestProjectTrigger("ProjectTriggers-2", "feed", actions.NewCreateReleaseAction("Channels-1"), filters.NewFeedTriggerFilter([]packages.DeploymentActionSlugPackage{{DeploymentActionSlug: "pkg-step"}}))
	webhook := newTestProjectTrigger("ProjectTriggers-3", "webhook", actions.NewRunRunbookAction(), filters.NewWebhookTriggerFilter(true, nil))
	target := newTestProjectTrigger("ProjectTriggers-4", "target", actions.NewAutoDeployAction(false), filters.NewDeploymentTargetFilter(nil, nil, nil, nil))
	scheduled := newTestProjectTrigger("ProjectTriggers-5", "scheduled", actions.NewRunRunbookAction(), filters.NewCronScheduledTriggerFilter("0 9 * * 1-5", "UTC"))

	all := []*triggers.ProjectTrigger{git, feed, webhook, target, scheduled}

	kinds := []struct {
		kind     projectTriggerKind
		expected []*triggers.ProjectTrigger
	}{
		{projectTriggerKindGit, []*triggers.ProjectTrigger{git}},
		{projectTriggerKindExternalFeed, []*triggers.ProjectTrigger{feed}},
		{projectTriggerKindWebhook, []*triggers.ProjectTrigger{webhook}},
		{projectTriggerKindDeploymentTarget, []*triggers.ProjectTrigger{target}},
		{projectTriggerKindScheduled, []*triggers.ProjectTrigger{scheduled}},
	}

	for _, kind := range kinds {
		require.Equal(t, kind.expected, selectProjectTriggers(all, kind.kind))
	}
}

// A Git trigger and a webhook trigger asking for the same action are only
// distinguishable by their filters, which is why the action type is not part of
// the classification.
func TestProjectTriggerKindDoesNotUseTheActionType(t *testing.T) {
	git := newTestProjectTrigger("ProjectTriggers-1", "git", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	runbookWebhook := newTestProjectTrigger("ProjectTriggers-2", "webhook", actions.NewRunRunbookAction(), filters.NewWebhookTriggerFilter(false, core.NewSensitiveValue("s3cr3t")))

	require.False(t, projectTriggerKindWebhook.matches(git))
	require.False(t, projectTriggerKindGit.matches(runbookWebhook))
}

func TestProjectTriggerKindRejectsATriggerWithoutAKnownFilter(t *testing.T) {
	kinds := []projectTriggerKind{
		projectTriggerKindGit,
		projectTriggerKindWebhook,
		projectTriggerKindExternalFeed,
		projectTriggerKindDeploymentTarget,
		projectTriggerKindScheduled,
	}

	// A filter the SDK does not decode - DaysPerWeekSchedule today - arrives as a
	// nil interface, and a trigger without a filter must not be reported by any
	// data source.
	unknown := newTestProjectTrigger("ProjectTriggers-1", "unknown", actions.NewRunRunbookAction(), nil)

	for _, kind := range kinds {
		require.False(t, kind.matches(unknown))
		require.False(t, kind.matches(nil))
	}
}

func TestFilterProjectTriggersAppliesIdsExactNameAndPartialName(t *testing.T) {
	first := newTestProjectTrigger("ProjectTriggers-1", "Build Queue Watcher", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	second := newTestProjectTrigger("ProjectTriggers-2", "Release Queue Watcher", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	all := []*triggers.ProjectTrigger{first, second}

	require.Equal(t, []*triggers.ProjectTrigger{first, second}, filterProjectTriggers(all, nil, "", ""))
	require.Equal(t, []*triggers.ProjectTrigger{second}, filterProjectTriggers(all, []string{"ProjectTriggers-2"}, "", ""))
	// The exact name filter ignores case, which is how Octopus compares trigger
	// names within a project.
	require.Equal(t, []*triggers.ProjectTrigger{first}, filterProjectTriggers(all, nil, "build queue watcher", ""))
	require.Equal(t, []*triggers.ProjectTrigger{}, filterProjectTriggers(all, nil, "Queue Watcher", ""))
	require.Equal(t, []*triggers.ProjectTrigger{first, second}, filterProjectTriggers(all, nil, "", "queue watcher"))
	require.Equal(t, []*triggers.ProjectTrigger{first}, filterProjectTriggers(all, nil, "", "build"))
	require.Equal(t, []*triggers.ProjectTrigger{}, filterProjectTriggers(all, []string{"ProjectTriggers-2"}, "build", ""))
}

func TestPageProjectTriggersMovesTheWindowOverAnOrderedResult(t *testing.T) {
	first := newTestProjectTrigger("ProjectTriggers-1", "a", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	second := newTestProjectTrigger("ProjectTriggers-2", "b", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	third := newTestProjectTrigger("ProjectTriggers-3", "c", actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
	all := []*triggers.ProjectTrigger{first, second, third}

	require.Equal(t, []*triggers.ProjectTrigger{first, second, third}, pageProjectTriggers(all, 0, 0))
	require.Equal(t, []*triggers.ProjectTrigger{first}, pageProjectTriggers(all, 0, 1))
	require.Equal(t, []*triggers.ProjectTrigger{second}, pageProjectTriggers(all, 1, 1))
	require.Equal(t, []*triggers.ProjectTrigger{third}, pageProjectTriggers(all, 2, 0))
	require.Equal(t, []*triggers.ProjectTrigger{}, pageProjectTriggers(all, 5, 0))
}
