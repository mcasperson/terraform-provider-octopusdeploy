package octopusdeploy_framework

import (
	"context"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
	}
	for input, want := range cases {
		if got := normalizeGitLabBaseURL(input); got != want {
			t.Errorf("normalizeGitLabBaseURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFlattenGitLabConnectionKeepsAConfiguredURLOctopusOnlyNormalised(t *testing.T) {
	model := schemas.GitLabConnectionResourceModel{BaseURL: types.StringValue("https://GitLab.example.com")}
	connection := &gitLabConnection{ID: "GitLabConnections-1", BaseURL: "https://gitlab.example.com/"}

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
		{ID: "GitLabConnections-1", DisplayName: "Corporate GitLab", Scope: &gitLabConnectionScope{AvailableToAllSpaces: true}},
		{ID: "GitLabConnections-2", DisplayName: "Team GitLab", Scope: &gitLabConnectionScope{AvailableToSpaceIDs: []string{"Spaces-2"}}},
		{ID: "GitLabConnections-3", DisplayName: "Hub only", Scope: &gitLabConnectionScope{AvailableToPlatformHub: true}},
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
		"no filter":         {filter: gitLabConnectionFilter{}, want: []string{"GitLabConnections-1", "GitLabConnections-2", "GitLabConnections-3"}},
		"ids":               {filter: gitLabConnectionFilter{IDs: []string{"gitlabconnections-2"}}, want: []string{"GitLabConnections-2"}},
		"partial name":      {filter: gitLabConnectionFilter{PartialName: "gitlab"}, want: []string{"GitLabConnections-1", "GitLabConnections-2"}},
		"space listed":      {filter: gitLabConnectionFilter{SpaceID: "Spaces-2"}, want: []string{"GitLabConnections-1", "GitLabConnections-2"}},
		"space not listed":  {filter: gitLabConnectionFilter{SpaceID: "Spaces-9"}, want: []string{"GitLabConnections-1"}},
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
