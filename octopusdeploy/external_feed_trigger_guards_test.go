package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/stretchr/testify/require"
)

func action(name, slug string, isDisabled bool, channels []string, pkgs ...feedTriggerPackageReference) feedTriggerProcessAction {
	return feedTriggerProcessAction{Name: name, Slug: slug, IsDisabled: isDisabled, Channels: channels, Packages: pkgs}
}

func pkg(id, name string) feedTriggerPackageReference {
	return feedTriggerPackageReference{ID: id, Name: name}
}

func TestFeedTriggerPackageProblem(t *testing.T) {
	primary := pkg("PackageReference-1", "")
	named := pkg("PackageReference-2", "probe.lib")

	steps := []feedTriggerProcessAction{
		action("Run script", "run-script", false, nil, primary, named),
		action("Disabled step", "disabled-step", true, nil, primary),
		action("Web only", "web-step", false, []string{"Channels-10"}, primary),
	}

	for _, test := range []struct {
		name         string
		watched      packages.DeploymentActionSlugPackage
		channelID    string
		channelName  string
		wantProblem  bool
		wantContains string
	}{
		{"slug missing", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "no-such-step"}, "Channels-1", "", true, "case-sensitive"},
		{"slug match is case sensitive", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "RUN-SCRIPT"}, "Channels-1", "", true, "case-sensitive"},
		{"disabled step", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "disabled-step"}, "Channels-1", "", true, "disabled"},
		{"step restricted to other channels", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "web-step"}, "Channels-99", "", true, "only runs in the channels"},
		{"step restricted to trigger channel by id", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "web-step"}, "Channels-10", "", false, ""},
		{"step restricted to trigger channel by name", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "web-step"}, "Channels-10", "web-channel", false, ""},
		{"primary package present", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "run-script"}, "Channels-1", "", false, ""},
		{"named package by name", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "run-script", PackageReference: "probe.lib"}, "Channels-1", "", false, ""},
		{"named package by id", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "run-script", PackageReference: "PackageReference-2"}, "Channels-1", "", false, ""},
		{"reference ignores case", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "run-script", PackageReference: "PROBE.LIB"}, "Channels-1", "", false, ""},
		{"reference missing", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "run-script", PackageReference: "removed.pkg"}, "Channels-1", "", true, "has no package reference"},
		{"primary absent", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "run-script", PackageReference: ""}, "Channels-1", "", false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			// A step with no packages at all, for the "primary absent" reasoning.
			problem := feedTriggerPackageProblem(steps, test.channelID, test.channelName, test.watched)
			if test.wantProblem {
				require.NotEmpty(t, problem, test.name)
				require.Contains(t, problem, test.wantContains, test.name)
			} else {
				require.Empty(t, problem, test.name)
			}
		})
	}

	// A step that has only a named package has no primary, so watching "" warns.
	noPrimary := []feedTriggerProcessAction{action("Only named", "only-named", false, nil, named)}
	problem := feedTriggerPackageProblem(noPrimary, "Channels-1", "", packages.DeploymentActionSlugPackage{DeploymentActionSlug: "only-named"})
	require.Contains(t, problem, "no primary package")
}

func TestFeedTriggerChannelApplies(t *testing.T) {
	require.True(t, feedTriggerChannelApplies([]string{"Channels-10"}, "Channels-10", ""))
	require.True(t, feedTriggerChannelApplies([]string{"channels-10"}, "Channels-10", ""))
	require.True(t, feedTriggerChannelApplies([]string{"web"}, "Channels-10", "web"))
	require.True(t, feedTriggerChannelApplies([]string{"WEB", "other"}, "Channels-10", "web"))
	require.False(t, feedTriggerChannelApplies([]string{"Channels-11"}, "Channels-10", ""))
	require.False(t, feedTriggerChannelApplies([]string{"other"}, "Channels-10", "web"))
}

func TestFeedTriggerPackageProblemsEmpty(t *testing.T) {
	// No packages is reported without reading the deployment process, so a nil
	// client path is never reached.
	problems := feedTriggerPackageProblems(nil, "", "", "", nil)
	require.Len(t, problems, 1)
	require.Contains(t, problems[0], "watches no packages")
}
