package octopusdeploy_framework

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// gitTriggerGuardFake answers the three routes the guards read: the project,
// its resolved deployment process, and the trigger's channel. The process and
// the channel are configurable so a test can hold any shape Octopus accepts.
type gitTriggerGuardFake struct {
	projectStatus     int
	processStatus     int
	process           string
	channelName       string
	versionControlled bool
	requests          []string
}

func (f *gitTriggerGuardFake) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/deploymentprocesses/resolved"):
			if f.processStatus != 0 {
				w.WriteHeader(f.processStatus)
				_, _ = w.Write([]byte(`{"ErrorMessage":"the process could not be read"}`))
				return
			}
			_, _ = w.Write([]byte(f.process))
		case strings.Contains(r.URL.Path, "/channels/"):
			if f.channelName == "" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Id": "Channels-7", "Name": f.channelName})
		default:
			if f.projectStatus != 0 {
				w.WriteHeader(f.projectStatus)
				_, _ = w.Write([]byte(`{"ErrorMessage":"the project could not be read"}`))
				return
			}
			settings := `{"Type":"Database"}`
			if strings.Contains(r.URL.Path, "/main/") || f.versionControlled {
				settings = `{"Type":"VersionControlled","DefaultBranch":"main","Url":"https://github.com/octopus/demo.git"}`
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Id": "Projects-1", "SpaceId": "Spaces-1", "Name": "test",
				"LifecycleId": "Lifecycles-1", "ProjectGroupId": "ProjectGroups-1",
				"PersistenceSettings": json.RawMessage(settings),
			})
		}
	}
}

func (f *gitTriggerGuardFake) client(t *testing.T) *client.Client {
	t.Helper()
	server := httptest.NewServer(f.handler())
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
	require.NoError(t, err)
	return octopus
}

func TestGitTriggerGuardsWarnAboutSourcesThatNeverFire(t *testing.T) {
	const (
		runStep         = `{"Name":"Run","Slug":"run","IsDisabled":false,"Channels":[],"GitDependencies":[{"Name":"my_lib"}],"Properties":{"Octopus.Action.Script.ScriptSource":"Inline"}}`
		deadStep        = `{"Name":"Disabled","Slug":"disabled","IsDisabled":true,"Channels":[],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}`
		scopedStep      = `{"Name":"Scoped","Slug":"scoped","IsDisabled":false,"Channels":["Channels-7"],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}`
		otherScopedStep = `{"Name":"Scoped","Slug":"scoped","IsDisabled":false,"Channels":["Channels-8"],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}`
		nameScopedStep  = `{"Name":"Scoped","Slug":"scoped","IsDisabled":false,"Channels":["Release"],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}`
		noDepStep       = `{"Name":"Plain","Slug":"plain","IsDisabled":false,"Channels":[],"GitDependencies":[],"Properties":{}}`
		repoStep        = `{"Name":"Repo","Slug":"repo","IsDisabled":false,"Channels":[],"GitDependencies":[],"Properties":{"Octopus.Action.GitRepository.Source":"Project","Octopus.Action.Script.ScriptSource":"GitRepository"}}`
		upperStep       = `{"Name":"Run","Slug":"Run","IsDisabled":false,"Channels":[],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}`
	)

	for _, test := range []struct {
		name           string
		process        string
		versionControl bool
		channelName    string
		source         [3]string // slug, dependency name, unused
		wantWarnings   int
		wantContains   string
	}{
		{name: "a source that watches an enabled step", process: `[` + runStep + `]`, source: [3]string{"run", "my_lib", ""}, wantWarnings: 0},
		{name: "a disabled step", process: `[` + deadStep + `]`, source: [3]string{"disabled", "my_lib", ""}, wantWarnings: 1, wantContains: "disabled"},
		{name: "a step restricted to other channels", process: `[` + otherScopedStep + `]`, source: [3]string{"scoped", "my_lib", ""}, channelName: "Release", wantWarnings: 1, wantContains: "only runs in"},
		{name: "a step restricted to the trigger's channel by ID", process: `[` + scopedStep + `]`, source: [3]string{"scoped", "my_lib", ""}, wantWarnings: 0},
		{name: "a step restricted to the trigger's channel by name", process: `[` + nameScopedStep + `]`, source: [3]string{"scoped", "my_lib", ""}, channelName: "Release", wantWarnings: 0},
		{name: "a step that lost its git dependency", process: `[` + noDepStep + `]`, source: [3]string{"plain", "my_lib", ""}, wantWarnings: 1, wantContains: "no git dependency"},
		{name: "an empty dependency name on an ordinary step", process: `[` + noDepStep + `]`, source: [3]string{"plain", "", ""}, wantWarnings: 1, wantContains: "project's repository"},
		{name: "an empty dependency name on a project repository step of a project without one", process: `[` + repoStep + `]`, source: [3]string{"repo", "", ""}, wantWarnings: 1, wantContains: "not version controlled"},
		{name: "an empty dependency name on a project repository step of a version controlled project", process: `[` + repoStep + `]`, versionControl: true, source: [3]string{"repo", "", ""}, wantWarnings: 0},
		// A property Octopus answers as anything other than a string is dropped,
		// and the two that decide the answer are still read.
		{name: "a project repository step with a property that is not a string", process: `[{"Name":"Repo","Slug":"repo","IsDisabled":false,"Channels":[],"GitDependencies":[],"Properties":{"Octopus.Action.GitRepository.Source":"Project","Octopus.Action.Script.ScriptSource":"GitRepository","Octopus.Action.SomeNumber":42}}]`, source: [3]string{"repo", "", ""}, wantWarnings: 1, wantContains: "not version controlled"},
		{name: "a step that is gone", process: `[]`, source: [3]string{"run", "my_lib", ""}, wantWarnings: 1, wantContains: "no step with the slug"},
		{name: "a slug in another case", process: `[` + upperStep + `]`, source: [3]string{"run", "my_lib", ""}, wantWarnings: 1, wantContains: "no step with the slug"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &gitTriggerGuardFake{process: `{"Steps":[{"Actions":` + test.process + `}]}`, channelName: test.channelName}
			if test.versionControl {
				fake.versionControlled = true
			}
			resource := &gitTriggerResource{Config: &Config{Client: fake.client(t)}}
			data := &schemas.GitTriggerResourceModel{
				SpaceId:   types.StringValue("Spaces-1"),
				ProjectId: types.StringValue("Projects-1"),
				ChannelId: types.StringValue("Channels-7"),
				Sources:   gitTriggerTestSources(t, test.source),
			}
			diags := &diag.Diagnostics{}
			resource.warnAboutGitTriggerSources(data, diags)

			require.Equal(t, test.wantWarnings, diags.WarningsCount(), "%v", diags)
			if test.wantContains != "" {
				require.Contains(t, diags.Warnings()[0].Detail(), test.wantContains)
			}
		})
	}
}

func TestGitTriggerGuardsWarnAboutATriggerThatWatchesNothing(t *testing.T) {
	fake := &gitTriggerGuardFake{process: `{"Steps":[]}`}
	resource := &gitTriggerResource{Config: &Config{Client: fake.client(t)}}
	data := &schemas.GitTriggerResourceModel{
		SpaceId:   types.StringValue("Spaces-1"),
		ProjectId: types.StringValue("Projects-1"),
		ChannelId: types.StringValue("Channels-7"),
		Sources:   gitTriggerTestSources(t),
	}
	diags := &diag.Diagnostics{}
	resource.warnAboutGitTriggerSources(data, diags)

	require.Equal(t, 1, diags.WarningsCount())
	require.Contains(t, diags.Warnings()[0].Detail(), "watches no deployment actions")
	// Nothing else is read: the answer is already known from the configuration.
	// The client constructor asks /api/ and /api/Spaces-1 for itself, so the
	// check is that no project, process or channel was read.
	for _, path := range fake.requests {
		require.NotContains(t, path, "/projects/")
		require.NotContains(t, path, "/deploymentprocesses")
		require.NotContains(t, path, "/channels/")
	}
}

// A process that cannot be read is not a reason to warn: the trigger is stored
// and the read may fail for a reason that has nothing to do with it.
func TestGitTriggerGuardsSayNothingWhenTheProcessCannotBeRead(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusNotFound} {
		fake := &gitTriggerGuardFake{processStatus: status, process: `{"Steps":[]}`}
		resource := &gitTriggerResource{Config: &Config{Client: fake.client(t)}}
		data := &schemas.GitTriggerResourceModel{
			SpaceId:   types.StringValue("Spaces-1"),
			ProjectId: types.StringValue("Projects-1"),
			ChannelId: types.StringValue("Channels-7"),
			Sources:   gitTriggerTestSources(t, [3]string{"run", "my_lib", ""}),
		}
		diags := &diag.Diagnostics{}
		resource.warnAboutGitTriggerSources(data, diags)
		require.Equal(t, 0, diags.WarningsCount(), "status %d", status)
	}
}

// The route without a git reference refuses a version controlled project, so
// the guards read the process of its default branch, which is also what the
// trigger's runtime loader reads.
func TestGitTriggerGuardsReadTheDefaultBranchOfAVersionControlledProject(t *testing.T) {
	fake := &gitTriggerGuardFake{versionControlled: true, process: `{"Steps":[{"Actions":[{"Name":"Run","Slug":"run","IsDisabled":false,"Channels":[],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}]}]}`}
	resource := &gitTriggerResource{Config: &Config{Client: fake.client(t)}}
	data := &schemas.GitTriggerResourceModel{
		SpaceId:   types.StringValue("Spaces-1"),
		ProjectId: types.StringValue("Projects-1"),
		ChannelId: types.StringValue("Channels-7"),
		Sources:   gitTriggerTestSources(t, [3]string{"run", "my_lib", ""}),
	}
	diags := &diag.Diagnostics{}
	resource.warnAboutGitTriggerSources(data, diags)

	require.Equal(t, 0, diags.WarningsCount(), "%v", diags)
	require.Contains(t, strings.Join(fake.requests, " "), "/api/Spaces-1/projects/Projects-1/main/deploymentprocesses/resolved")
}

func TestGitTriggerGuardsReadThePlainRouteForADatabaseProject(t *testing.T) {
	fake := &gitTriggerGuardFake{process: `{"Steps":[{"Actions":[{"Name":"Run","Slug":"run","IsDisabled":false,"Channels":[],"GitDependencies":[{"Name":"my_lib"}],"Properties":{}}]}]}`}
	resource := &gitTriggerResource{Config: &Config{Client: fake.client(t)}}
	data := &schemas.GitTriggerResourceModel{
		SpaceId:   types.StringValue("Spaces-1"),
		ProjectId: types.StringValue("Projects-1"),
		ChannelId: types.StringValue("Channels-7"),
		Sources:   gitTriggerTestSources(t, [3]string{"run", "my_lib", ""}),
	}
	diags := &diag.Diagnostics{}
	resource.warnAboutGitTriggerSources(data, diags)

	require.Equal(t, 0, diags.WarningsCount(), "%v", diags)
	require.Contains(t, strings.Join(fake.requests, " "), "/api/Spaces-1/projects/Projects-1/deploymentprocesses/resolved")
}

// gitTriggerTestSources builds the sources list of the resource model. The
// third element of each source is unused and kept so the table above stays
// readable.
func gitTriggerTestSources(t *testing.T, sources ...[3]string) types.List {
	t.Helper()
	elements := make([]attr.Value, 0, len(sources))
	for _, source := range sources {
		object, diags := types.ObjectValue(sourcesObjectType(), map[string]attr.Value{
			"deployment_action_slug": types.StringValue(source[0]),
			"git_dependency_name":    types.StringValue(source[1]),
			"include_file_paths":     types.ListValueMust(types.StringType, []attr.Value{}),
			"exclude_file_paths":     types.ListValueMust(types.StringType, []attr.Value{}),
		})
		require.False(t, diags.HasError())
		elements = append(elements, object)
	}
	list, diags := types.ListValue(types.ObjectType{AttrTypes: sourcesObjectType()}, elements)
	require.False(t, diags.HasError())
	return list
}
