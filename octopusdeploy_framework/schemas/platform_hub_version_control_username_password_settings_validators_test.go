package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPlatformHubVersionControlUsernamePasswordValidators(t *testing.T) {
	cases := []struct {
		name      string
		validator validator.String
		value     string
		wantError bool
	}{
		{"url blank", platformHubVersionControlURLValidator{}, "", true},
		{"url whitespace only", platformHubVersionControlURLValidator{}, "  ", true},
		{"url unparseable", platformHubVersionControlURLValidator{}, "not a url", true},
		{"url https", platformHubVersionControlURLValidator{}, "https://github.com/acme/hello-world.git", false},
		{"url scp form", platformHubVersionControlURLValidator{}, "git@github.com:acme/hello-world.git", false},
		{"url padded", platformHubVersionControlURLValidator{}, " https://github.com/acme/hello-world.git ", false},
		{"url relative", platformHubVersionControlURLValidator{}, "/relative/path", false},
		{"branch blank", platformHubVersionControlDefaultBranchValidator{}, "", true},
		{"branch padded", platformHubVersionControlDefaultBranchValidator{}, " main ", true},
		{"branch with space", platformHubVersionControlDefaultBranchValidator{}, "my branch", true},
		{"branch slash", platformHubVersionControlDefaultBranchValidator{}, "feature/x", false},
		{"branch main", platformHubVersionControlDefaultBranchValidator{}, "main", false},
		{"base path blank", platformHubVersionControlBasePathValidator{}, "", true},
		{"base path padded", platformHubVersionControlBasePathValidator{}, " .octopus ", false},
		{"username blank", platformHubVersionControlUsernameValidator{}, "  ", true},
		{"username padded", platformHubVersionControlUsernameValidator{}, " probe-user ", false},
		{"password empty", platformHubVersionControlPasswordValidator{}, "", true},
		{"password padded", platformHubVersionControlPasswordValidator{}, " pass ", false},
		{"git credential id canonical", platformHubVersionControlGitCredentialIDValidator{}, "GitCredentials-42", false},
		{"git credential id blank", platformHubVersionControlGitCredentialIDValidator{}, "", true},
		{"git credential id whitespace", platformHubVersionControlGitCredentialIDValidator{}, "  ", true},
		{"git credential id padded", platformHubVersionControlGitCredentialIDValidator{}, " GitCredentials-42 ", true},
		{"git credential id lower case", platformHubVersionControlGitCredentialIDValidator{}, "gitcredentials-42", true},
		{"git credential id wrong prefix", platformHubVersionControlGitCredentialIDValidator{}, "Spaces-1", true},
		{"git credential id non numeric", platformHubVersionControlGitCredentialIDValidator{}, "GitCredentials-abc", true},
		{"github connection id canonical", platformHubVersionControlGitHubConnectionIDValidator{}, "GitHubAppConnections-42", false},
		{"github connection id blank", platformHubVersionControlGitHubConnectionIDValidator{}, "", true},
		{"github connection id whitespace", platformHubVersionControlGitHubConnectionIDValidator{}, "  ", true},
		{"github connection id padded", platformHubVersionControlGitHubConnectionIDValidator{}, " GitHubAppConnections-42 ", true},
		{"github connection id lower case", platformHubVersionControlGitHubConnectionIDValidator{}, "githubappconnections-42", true},
		{"github connection id wrong prefix", platformHubVersionControlGitHubConnectionIDValidator{}, "GitCredentials-42", true},
		{"github connection id non numeric", platformHubVersionControlGitHubConnectionIDValidator{}, "GitHubAppConnections-abc", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := validator.StringResponse{}
			c.validator.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(c.value)}, &resp)
			if resp.Diagnostics.HasError() != c.wantError {
				t.Errorf("value %q: HasError=%v, want %v (%v)", c.value, resp.Diagnostics.HasError(), c.wantError, resp.Diagnostics)
			}
		})
	}
}

func TestPlatformHubVersionControlProtectedPatternsValidator(t *testing.T) {
	cases := []struct {
		patterns  []string
		wantError bool
	}{
		{[]string{"release/*", "hotfix/*"}, false},
		{[]string{""}, true},
		{[]string{" release/* "}, true},
		{[]string{"release/*", " "}, true},
	}
	for _, c := range cases {
		elements := make([]attr.Value, 0, len(c.patterns))
		for _, p := range c.patterns {
			elements = append(elements, types.StringValue(p))
		}
		set := types.SetValueMust(types.StringType, elements)
		resp := validator.SetResponse{}
		platformHubVersionControlProtectedPatternsValidator{}.ValidateSet(context.Background(), validator.SetRequest{ConfigValue: set}, &resp)
		if resp.Diagnostics.HasError() != c.wantError {
			t.Errorf("patterns %v: HasError=%v, want %v", c.patterns, resp.Diagnostics.HasError(), c.wantError)
		}
	}
}
