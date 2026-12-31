package octopusdeploy_framework

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func platformHubVersionControlTestCommon(patterns []string) schemas.PlatformHubVersionControlSettingsCommonModel {
	set := types.SetNull(types.StringType)
	if patterns != nil {
		elements := make([]attr.Value, 0, len(patterns))
		for _, pattern := range patterns {
			elements = append(elements, types.StringValue(pattern))
		}
		set = types.SetValueMust(types.StringType, elements)
	}
	return schemas.PlatformHubVersionControlSettingsCommonModel{
		URL:                         types.StringValue("https://github.com/acme/platform-hub.git"),
		DefaultBranch:               types.StringValue("main"),
		BasePath:                    types.StringValue(".octopus"),
		ProtectedDefaultBranch:      types.BoolValue(true),
		ProtectedBranchNamePatterns: set,
	}
}

func platformHubVersionControlTestJSON(t *testing.T, settings *platformHubVersionControlSettings) map[string]interface{} {
	t.Helper()
	body, err := json.Marshal(settings)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return decoded
}

func TestPlatformHubVersionControlLibrarySettingsRequestSendsAReferenceCredential(t *testing.T) {
	plan := schemas.PlatformHubVersionControlLibrarySettingsResourceModel{
		GitCredentialID: types.StringValue("PlatformHubGitCredentials-1"),
		PlatformHubVersionControlSettingsCommonModel: platformHubVersionControlTestCommon([]string{"release/*"}),
	}

	body := platformHubVersionControlTestJSON(t, newPlatformHubVersionControlLibrarySettingsRequest(plan))

	want := map[string]interface{}{
		"Url":                         "https://github.com/acme/platform-hub.git",
		"DefaultBranch":               "main",
		"BasePath":                    ".octopus",
		"ProtectedDefaultBranch":      true,
		"ProtectedBranchNamePatterns": []interface{}{"release/*"},
		"Credentials":                 map[string]interface{}{"Type": "Reference", "Id": "PlatformHubGitCredentials-1"},
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("request body\n got: %#v\nwant: %#v", body, want)
	}
}

func TestPlatformHubVersionControlGitHubSettingsRequestSendsAGitHubCredential(t *testing.T) {
	plan := schemas.PlatformHubVersionControlGitHubSettingsResourceModel{
		GitHubConnectionID:                           types.StringValue("GitHubAppConnections-7"),
		PlatformHubVersionControlSettingsCommonModel: platformHubVersionControlTestCommon(nil),
	}

	body := platformHubVersionControlTestJSON(t, newPlatformHubVersionControlGitHubSettingsRequest(plan))

	credentials, _ := body["Credentials"].(map[string]interface{})
	if want := map[string]interface{}{"Type": "GitHub", "Id": "GitHubAppConnections-7"}; !reflect.DeepEqual(credentials, want) {
		t.Fatalf("credentials\n got: %#v\nwant: %#v", credentials, want)
	}
	// The modify endpoint replaces the whole configuration, so an absent pattern set must be sent
	// as an empty array, never null or omitted.
	patterns, present := body["ProtectedBranchNamePatterns"]
	if !present {
		t.Fatalf("ProtectedBranchNamePatterns was omitted")
	}
	if list, ok := patterns.([]interface{}); !ok || len(list) != 0 {
		t.Fatalf("ProtectedBranchNamePatterns = %#v, want []", patterns)
	}
}

func TestPlatformHubVersionControlSettingsUnmarshalsEachCredentialType(t *testing.T) {
	cases := map[string]platformHubVersionControlCredentials{
		`{"Type":"Anonymous"}`: {Type: "Anonymous"},
		`{"Type":"UsernamePassword","Username":"git-user","Password":{"HasValue":true,"NewValue":null}}`: {Type: "UsernamePassword", Username: "git-user", Password: &platformHubVersionControlSensitiveValue{HasValue: true}},
		`{"Type":"Reference","Id":"PlatformHubGitCredentials-3"}`:                                        {Type: "Reference", ID: "PlatformHubGitCredentials-3"},
		`{"Type":"GitHub","Id":"GitHubAppConnections-2"}`:                                                {Type: "GitHub", ID: "GitHubAppConnections-2"},
	}
	for credentials, want := range cases {
		var settings platformHubVersionControlSettings
		body := `{"Url":"https://example.com/r.git","DefaultBranch":"main","BasePath":".octopus","Credentials":` + credentials + `}`
		if err := json.Unmarshal([]byte(body), &settings); err != nil {
			t.Fatalf("%s: %v", credentials, err)
		}
		gotPassword, wantPassword := settings.Credentials.Password, want.Password
		settings.Credentials.Password, want.Password = nil, nil
		if settings.Credentials != want {
			t.Errorf("%s: got %#v, want %#v", credentials, settings.Credentials, want)
		}
		if (gotPassword == nil) != (wantPassword == nil) || (gotPassword != nil && wantPassword != nil && gotPassword.HasValue != wantPassword.HasValue) {
			t.Errorf("%s: password got %#v, want %#v", credentials, gotPassword, wantPassword)
		}
	}
}

func TestFlattenPlatformHubVersionControlLibrarySettings(t *testing.T) {
	model := flattenPlatformHubVersionControlLibrarySettings(&platformHubVersionControlSettings{
		URL:                         "https://github.com/acme/platform-hub.git",
		Credentials:                 platformHubVersionControlCredentials{Type: "Reference", ID: "PlatformHubGitCredentials-1"},
		DefaultBranch:               "main",
		BasePath:                    ".octopus",
		ProtectedDefaultBranch:      true,
		ProtectedBranchNamePatterns: []string{"release/*", "hotfix/*"},
	})

	if model.ID.ValueString() != schemas.PlatformHubVersionControlSettingsID {
		t.Errorf("id = %q", model.ID.ValueString())
	}
	if model.GitCredentialID.ValueString() != "PlatformHubGitCredentials-1" {
		t.Errorf("git_credential_id = %q", model.GitCredentialID.ValueString())
	}
	if !model.ProtectedDefaultBranch.ValueBool() {
		t.Errorf("protected_default_branch = false")
	}
	if got := platformHubVersionControlTestSetValues(model.ProtectedBranchNamePatterns); !reflect.DeepEqual(got, []string{"hotfix/*", "release/*"}) {
		t.Errorf("protected_branch_name_patterns = %v", got)
	}
}

func TestFlattenPlatformHubVersionControlGitHubSettingsAnswersNoPatternsAsAnEmptySet(t *testing.T) {
	model := flattenPlatformHubVersionControlGitHubSettings(&platformHubVersionControlSettings{
		URL:           "https://github.com/acme/platform-hub.git",
		Credentials:   platformHubVersionControlCredentials{Type: "GitHub", ID: "GitHubAppConnections-7"},
		DefaultBranch: "main",
		BasePath:      ".octopus",
	})

	if model.GitHubConnectionID.ValueString() != "GitHubAppConnections-7" {
		t.Errorf("github_connection_id = %q", model.GitHubConnectionID.ValueString())
	}
	// The schema defaults the attribute to an empty set; a null here would be a perpetual diff.
	if model.ProtectedBranchNamePatterns.IsNull() || len(model.ProtectedBranchNamePatterns.Elements()) != 0 {
		t.Errorf("protected_branch_name_patterns = %v, want empty set", model.ProtectedBranchNamePatterns)
	}
}

func TestIsPlatformHubVersionControlConfiguredWith(t *testing.T) {
	reference := &platformHubVersionControlSettings{URL: "https://example.com/r.git", Credentials: platformHubVersionControlCredentials{Type: "Reference", ID: "x"}}
	unconfigured := &platformHubVersionControlSettings{Credentials: platformHubVersionControlCredentials{Type: "Anonymous"}}

	if !isPlatformHubVersionControlConfiguredWith(reference, platformHubVersionControlCredentialTypeReference) {
		t.Errorf("reference settings not recognised")
	}
	if isPlatformHubVersionControlConfiguredWith(reference, platformHubVersionControlCredentialTypeGitHub) {
		t.Errorf("reference settings recognised as GitHub")
	}
	if isPlatformHubVersionControlConfiguredWith(unconfigured, platformHubVersionControlCredentialTypeAnonymous) {
		t.Errorf("an empty URL must count as unconfigured")
	}
	if isPlatformHubVersionControlConfiguredWith(nil, platformHubVersionControlCredentialTypeReference) {
		t.Errorf("nil settings recognised")
	}
}

func TestFlattenPlatformHubVersionControlSettingsDataSourceFillsOnlyTheMatchingCredentialField(t *testing.T) {
	base := platformHubVersionControlSettings{URL: "https://example.com/r.git", DefaultBranch: "main", BasePath: ".octopus"}

	cases := []struct {
		credentials                         platformHubVersionControlCredentials
		username, gitCredential, connection string
	}{
		{credentials: platformHubVersionControlCredentials{Type: "Anonymous"}},
		{credentials: platformHubVersionControlCredentials{Type: "UsernamePassword", Username: "git-user"}, username: "git-user"},
		{credentials: platformHubVersionControlCredentials{Type: "Reference", ID: "PlatformHubGitCredentials-1"}, gitCredential: "PlatformHubGitCredentials-1"},
		{credentials: platformHubVersionControlCredentials{Type: "GitHub", ID: "GitHubAppConnections-7"}, connection: "GitHubAppConnections-7"},
	}

	for _, c := range cases {
		settings := base
		settings.Credentials = c.credentials
		model := flattenPlatformHubVersionControlSettingsDataSource(&settings)

		if model.CredentialType.ValueString() != c.credentials.Type {
			t.Errorf("%s: credential_type = %q", c.credentials.Type, model.CredentialType.ValueString())
		}
		platformHubVersionControlTestOptional(t, c.credentials.Type+" username", model.Username, c.username)
		platformHubVersionControlTestOptional(t, c.credentials.Type+" git_credential_id", model.GitCredentialID, c.gitCredential)
		platformHubVersionControlTestOptional(t, c.credentials.Type+" github_connection_id", model.GitHubConnectionID, c.connection)
		if model.ProtectedBranchNamePatterns.IsNull() {
			t.Errorf("%s: protected_branch_name_patterns is null", c.credentials.Type)
		}
	}
}

func platformHubVersionControlTestOptional(t *testing.T, name string, value types.String, want string) {
	t.Helper()
	if want == "" {
		if !value.IsNull() {
			t.Errorf("%s = %q, want null", name, value.ValueString())
		}
		return
	}
	if value.ValueString() != want {
		t.Errorf("%s = %q, want %q", name, value.ValueString(), want)
	}
}

func platformHubVersionControlTestSetValues(set types.Set) []string {
	values := []string{}
	for _, element := range set.Elements() {
		values = append(values, element.(types.String).ValueString())
	}
	sort.Strings(values)
	return values
}
