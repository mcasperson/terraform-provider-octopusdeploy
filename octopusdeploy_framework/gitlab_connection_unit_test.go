package octopusdeploy_framework

import (
	"context"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestNormalizeGitLabBaseURL(t *testing.T) {
	cases := map[string]string{
		"https://gitlab.com":                    "https://gitlab.com/",
		"https://gitlab.com/":                   "https://gitlab.com/",
		"https://gitlab.com///":                 "https://gitlab.com/",
		"HTTPS://GitLab.Example.com/group/":     "https://gitlab.example.com/group/",
		"https://gitlab.example.com:443/":       "https://gitlab.example.com/",
		"http://gitlab.example.com:80":          "http://gitlab.example.com/",
		"https://gitlab.example.com:8443/x":     "https://gitlab.example.com:8443/x/",
		"https://gitlab.example.com/?a=b#c":     "https://gitlab.example.com/",
		"  https://gitlab.example.com/gitlab  ": "https://gitlab.example.com/gitlab/",
		"not a url":                             "not a url",
		// .NET's Uri writes a port as a number, so a zero-padded one normalises to the same URL
		"http://gitlab.example.com:08443/x": "http://gitlab.example.com:8443/x/",
		"http://gitlab.example.com:00080":   "http://gitlab.example.com/",
		// a space in the path is percent-encoded the same way by .NET and by Go's EscapedPath
		"http://gitlab.example.com/junk junk": "http://gitlab.example.com/junk%20junk/",
	}
	for input, want := range cases {
		if got := schemas.NormalizeGitLabBaseURL(input); got != want {
			t.Errorf("NormalizeGitLabBaseURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFlattenGitLabConnectionKeepsAConfiguredURLOctopusOnlyNormalised(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{BaseURL: types.StringValue("https://GitLab.example.com")}
	// Octopus answers the stored URL without the trailing slash
	connection := &gitLabConnection{ID: "GitLabConnections-1", BaseURL: "https://gitlab.example.com"}

	if diags := flattenGitLabConnection(context.Background(), connection, &model); diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}
	if got := model.BaseURL.ValueString(); got != "https://GitLab.example.com" {
		t.Fatalf("base_url = %q, want the configured spelling", got)
	}
}

func TestFlattenGitLabConnectionTakesADifferentURLFromOctopus(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{BaseURL: types.StringValue("https://old.example.com/")}
	connection := &gitLabConnection{ID: "GitLabConnections-1", BaseURL: "https://new.example.com/"}

	flattenGitLabConnection(context.Background(), connection, &model)
	if got := model.BaseURL.ValueString(); got != "https://new.example.com/" {
		t.Fatalf("base_url = %q, want Octopus's value", got)
	}
}

// Octopus trims the name and the application ID as it stores them and answers the trimmed value. A
// plan that held the configured one would fail the apply with an inconsistent result, so the flatten
// keeps the configured spelling whenever it means the same stored value.
func TestFlattenGitLabConnectionKeepsATrimmedValue(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{
		DisplayName:   types.StringValue("  GitLab  "),
		ApplicationID: types.StringValue(" gitlab-app "),
	}
	connection := &gitLabConnection{ID: "GitLabConnections-1", BaseURL: "https://gitlab.com/", DisplayName: "GitLab", ApplicationID: "gitlab-app"}

	if diags := flattenGitLabConnection(context.Background(), connection, &model); diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}
	if got := model.DisplayName.ValueString(); got != "  GitLab  " {
		t.Fatalf("display_name = %q, want the configured spelling", got)
	}
	if got := model.ApplicationID.ValueString(); got != " gitlab-app " {
		t.Fatalf("application_id = %q, want the configured spelling", got)
	}
}

func TestFlattenGitLabConnectionTakesAChangedValueFromOctopus(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{
		DisplayName:   types.StringValue("old"),
		ApplicationID: types.StringValue("old-app"),
	}
	connection := &gitLabConnection{ID: "GitLabConnections-1", BaseURL: "https://gitlab.com/", DisplayName: "new", ApplicationID: "new-app"}

	flattenGitLabConnection(context.Background(), connection, &model)
	if got := model.DisplayName.ValueString(); got != "new" {
		t.Fatalf("display_name = %q, want Octopus's value", got)
	}
	if got := model.ApplicationID.ValueString(); got != "new-app" {
		t.Fatalf("application_id = %q, want Octopus's value", got)
	}
}

// Octopus rewrites a space ID into its canonical form. A configuration that spells the ID differently
// would otherwise differ from the state on every plan.
func TestFlattenGitLabConnectionKeepsConfiguredSpaceIDSpelling(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{
		AvailableToSpaceIDs: types.SetValueMust(types.StringType, util.ToValueSlice([]string{"spaces-1"})),
	}
	connection := &gitLabConnection{
		ID:        "GitLabConnections-1",
		BaseURL:   "https://gitlab.com/",
		Scope:     &gitLabConnectionScope{AvailableToSpaceIDs: []string{"Spaces-1", "Spaces-2"}},
	}

	if diags := flattenGitLabConnection(context.Background(), connection, &model); diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}
	require.ElementsMatch(t, []string{"spaces-1", "Spaces-2"}, util.StringElements(model.AvailableToSpaceIDs))
}

func TestFlattenGitLabConnectionAnswersEmptyCollectionsForAMissingScope(t *testing.T) {
	var model schemas.GitLabConnectionResourceModel
	connection := &gitLabConnection{ID: "GitLabConnections-1", BaseURL: "https://gitlab.com/"}

	if diags := flattenGitLabConnection(context.Background(), connection, &model); diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}
	if model.AvailableToSpaceIDs.IsNull() || len(model.AvailableToSpaceIDs.Elements()) != 0 {
		t.Fatalf("available_to_space_ids = %v, want an empty set", model.AvailableToSpaceIDs)
	}
	if model.ReadTokenScopes.IsNull() || len(model.ReadTokenScopes.Elements()) != 0 {
		t.Fatalf("read_token_scopes = %v, want an empty set", model.ReadTokenScopes)
	}
	if got := model.ReadTokenExpiresAt.ValueString(); got != "" {
		t.Fatalf("read_token_expires_at = %q, want empty", got)
	}
}

func TestGitLabConnectionFilter(t *testing.T) {
	connections := []*gitLabConnection{
		{ID: "GitLabConnections-1", DisplayName: "Corporate GitLab", IsEnabled: true, Scope: &gitLabConnectionScope{AvailableToAllSpaces: true}},
		{ID: "GitLabConnections-2", DisplayName: "Team GitLab", IsEnabled: true, Scope: &gitLabConnectionScope{AvailableToSpaceIDs: []string{"Spaces-2"}}},
		{ID: "GitLabConnections-3", DisplayName: "Hub only", IsEnabled: true, Scope: &gitLabConnectionScope{AvailableToPlatformHub: true}},
		{ID: "GitLabConnections-4", DisplayName: "Disabled for Spaces-1", Scope: &gitLabConnectionScope{AvailableToSpaceIDs: []string{"Spaces-1"}}},
	}

	ids := func(found []*gitLabConnection) []string {
		result := []string{}
		for _, connection := range found {
			result = append(result, connection.ID)
		}
		return result
	}

	cases := map[string]struct {
		filter gitLabConnectionFilter
		want   []string
	}{
		"no filter":         {filter: gitLabConnectionFilter{}, want: []string{"GitLabConnections-1", "GitLabConnections-2", "GitLabConnections-3", "GitLabConnections-4"}},
		"ids":               {filter: gitLabConnectionFilter{IDs: []string{"gitlabconnections-2"}}, want: []string{"GitLabConnections-2"}},
		"partial name":      {filter: gitLabConnectionFilter{PartialName: "gitlab"}, want: []string{"GitLabConnections-1", "GitLabConnections-2"}},
		"space listed":      {filter: gitLabConnectionFilter{SpaceID: "Spaces-2"}, want: []string{"GitLabConnections-1", "GitLabConnections-2"}},
		"space not listed":  {filter: gitLabConnectionFilter{SpaceID: "Spaces-9"}, want: []string{"GitLabConnections-1"}},
		// a disabled connection lists Spaces-1 but is available to nothing, the way Octopus answers it
		"space, disabled":   {filter: gitLabConnectionFilter{SpaceID: "Spaces-1"}, want: []string{"GitLabConnections-1"}},
		"skip and take":     {filter: gitLabConnectionFilter{Skip: 1, Take: 1}, want: []string{"GitLabConnections-2"}},
		"skip past the end": {filter: gitLabConnectionFilter{Skip: 5}, want: []string{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := ids(c.filter.apply(connections))
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
}

func TestNewGitLabConnectionRequestAlwaysSendsBothSecretsAndAScope(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{
		DisplayName:            types.StringValue("GitLab"),
		BaseURL:                types.StringValue("https://gitlab.com/"),
		ApplicationID:          types.StringValue("app"),
		ApplicationSecret:      types.StringValue("secret"),
		ReadToken:              types.StringValue("token"),
		IsEnabled:              types.BoolValue(false),
		AvailableToAllSpaces:   types.BoolValue(false),
		AvailableToSpaceIDs:    types.SetNull(types.StringType),
		AvailableToPlatformHub: types.BoolValue(true),
	}

	request := newGitLabConnectionRequest("GitLabConnections-1", &model)
	if request.ApplicationSecret == nil || !request.ApplicationSecret.HasValue || request.ReadToken == nil || !request.ReadToken.HasValue {
		t.Fatalf("both secrets must be sent with a value: %+v", request)
	}
	if request.IsEnabled {
		t.Fatalf("is_enabled = false must be sent as false")
	}
	if request.Scope == nil || request.Scope.AvailableToSpaceIDs == nil || !request.Scope.AvailableToPlatformHub {
		t.Fatalf("scope = %+v, want an empty space list and Platform Hub access", request.Scope)
	}
}

func TestGitLabScopeProblem(t *testing.T) {
	require.Empty(t, gitLabScopeProblem(false, nil))
	require.Empty(t, gitLabScopeProblem(false, []string{"Spaces-1", "spaces-2"}))
	require.Empty(t, gitLabScopeProblem(true, nil))
	// the same spelling twice cannot reach it: a Terraform set holds one element per value
	require.Empty(t, gitLabScopeProblem(false, []string{"Spaces-1"}))

	require.Contains(t, gitLabScopeProblem(true, []string{"Spaces-1"}), "all spaces or to specific spaces")
	require.Contains(t, gitLabScopeProblem(false, []string{"Spaces-1", "spaces-1"}), "listed more than once")
}

func TestKeepConfiguredSpaceIDsAnswersOctopusSpellingForUnknownIDs(t *testing.T) {
	configured := types.SetValueMust(types.StringType, util.ToValueSlice([]string{"SPACES-1"}))
	got := keepConfiguredSpaceIDs(configured, []string{"Spaces-1", "Spaces-2", "spaces-2"})
	require.Equal(t, []string{"SPACES-1", "Spaces-2"}, got)
}

func TestKeepOctopusTrimmedValue(t *testing.T) {
	require.Equal(t, "  name  ", keepOctopusTrimmedValue(types.StringValue("  name  "), "name").ValueString())
	require.Equal(t, "name", keepOctopusTrimmedValue(types.StringValue("other"), "name").ValueString())
	require.Equal(t, "name", keepOctopusTrimmedValue(types.StringNull(), "name").ValueString())
	require.Equal(t, "name", keepOctopusTrimmedValue(types.StringUnknown(), "name").ValueString())
}