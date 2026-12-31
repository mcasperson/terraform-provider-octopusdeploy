package octopusdeploy_framework

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPlatformHubVersionControlUsernamePasswordSettingsRequestSendsSensitivePasswordAndProtection(t *testing.T) {
	plan := schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel{
		Username: types.StringValue("git-user"),
		Password: types.StringValue("not-a-real-password"),
		PlatformHubVersionControlSettingsCommonModel: platformHubVersionControlTestCommon([]string{"release/*"}),
	}

	body := platformHubVersionControlTestJSON(t, newPlatformHubVersionControlUsernamePasswordSettingsRequest(plan))
	want := map[string]interface{}{
		"Url":                         "https://github.com/acme/platform-hub.git",
		"DefaultBranch":               "main",
		"BasePath":                    ".octopus",
		"ProtectedDefaultBranch":      true,
		"ProtectedBranchNamePatterns": []interface{}{"release/*"},
		"Credentials": map[string]interface{}{
			"Type":     "UsernamePassword",
			"Username": "git-user",
			"Password": map[string]interface{}{"HasValue": true, "NewValue": "not-a-real-password"},
		},
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("request body\n got: %#v\nwant: %#v", body, want)
	}
}

func TestPlatformHubVersionControlUsernamePasswordSettingsUnmarshalsSensitivePassword(t *testing.T) {
	var settings platformHubVersionControlSettings
	if err := json.Unmarshal([]byte(`{"Url":"https://example.com/r.git","DefaultBranch":"main","BasePath":".octopus","Credentials":{"Type":"UsernamePassword","Username":"git-user","Password":{"HasValue":true,"NewValue":null,"Hint":null}}}`), &settings); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if settings.Credentials.Type != "UsernamePassword" || settings.Credentials.Username != "git-user" {
		t.Fatalf("credentials = %#v", settings.Credentials)
	}
	if settings.Credentials.Password == nil || !settings.Credentials.Password.HasValue {
		t.Fatalf("password = %#v, want HasValue=true", settings.Credentials.Password)
	}
}

func TestFlattenPlatformHubVersionControlUsernamePasswordSettingsPreservesPassword(t *testing.T) {
	previous := schemas.PlatformHubVersionControlUsernamePasswordSettingsResourceModel{Password: types.StringValue("kept-password")}
	model := flattenPlatformHubVersionControlUsernamePasswordSettings(&platformHubVersionControlSettings{
		URL:                         "https://github.com/acme/hello-world.git",
		Credentials:                 platformHubVersionControlCredentials{Type: "UsernamePassword", Username: "git-user"},
		DefaultBranch:               "develop",
		BasePath:                    ".octopus/updated",
		ProtectedDefaultBranch:      true,
		ProtectedBranchNamePatterns: []string{"release/*"},
	}, previous)

	if model.Password.ValueString() != "kept-password" {
		t.Errorf("password = %v, want kept-password", model.Password)
	}
	if model.Username.ValueString() != "git-user" {
		t.Errorf("username = %q", model.Username.ValueString())
	}
	if !model.ProtectedDefaultBranch.ValueBool() || len(model.ProtectedBranchNamePatterns.Elements()) != 1 {
		t.Errorf("protection dropped: %#v", model.PlatformHubVersionControlSettingsCommonModel)
	}
	if model.ID.ValueString() != schemas.PlatformHubVersionControlSettingsID {
		t.Errorf("id = %q", model.ID.ValueString())
	}
}
