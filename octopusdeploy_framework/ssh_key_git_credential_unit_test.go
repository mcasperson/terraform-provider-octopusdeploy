package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// Offline tests of the SSH key credential wire format, expand/flatten and data
// source filtering, shared by the space and Platform Hub resources. They need
// no Octopus instance; the acceptance tests live in
// resource_ssh_key_*_credential_test.go and the data source test file.

// The framework validates schemas only when a provider serves them, so a
// default without Computed or a similar mistake would otherwise surface first
// in an acceptance test.
func TestSshKeyGitCredentialSchemasAreValid(t *testing.T) {
	ctx := context.Background()
	for name, s := range map[string]interface {
		GetResourceSchema() resourceSchema.Schema
		GetDatasourceSchema() datasourceSchema.Schema
	}{
		"space":        schemas.SshKeyGitCredentialSchema{},
		"platform hub": schemas.PlatformHubSshKeyGitCredentialSchema{},
	} {
		require.False(t, s.GetResourceSchema().ValidateImplementation(ctx).HasError(), name+" resource")
		require.False(t, s.GetDatasourceSchema().ValidateImplementation(ctx).HasError(), name+" data source")

		attributes := s.GetResourceSchema().Attributes
		require.True(t, attributes["private_key"].IsSensitive(), name+" private_key must be sensitive")
		require.True(t, attributes["passphrase"].IsSensitive(), name+" passphrase must be sensitive")
	}

	require.Contains(t, schemas.SshKeyGitCredentialSchema{}.GetResourceSchema().Attributes, "space_id")
	require.NotContains(t, schemas.PlatformHubSshKeyGitCredentialSchema{}.GetResourceSchema().Attributes, "space_id")
}

func TestSshKeyGitCredentialPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/git-credentials/v2", sshKeyGitCredentialsPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/git-credentials/GitCredentials-7", sshKeyGitCredentialPath("Spaces-1", "GitCredentials-7"))
	require.Equal(t, "/api/Spaces-1/git-credentials/GitCredentials-7/v2", sshKeyGitCredentialModifyPath("Spaces-1", "GitCredentials-7"))
	require.Equal(t, "/api/platformhub/git-credentials/v2", platformHubSshKeyGitCredentialsPath())
	require.Equal(t, "/api/platformhub/git-credentials/GitCredentials-3", platformHubSshKeyGitCredentialPath("GitCredentials-3"))
	require.Equal(t, "/api/platformhub/git-credentials/GitCredentials-3/v2", platformHubSshKeyGitCredentialModifyPath("GitCredentials-3"))
}

func TestSshKeyGitCredentialListPath(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/git-credentials/v2?skip=0&take=2147483647",
		sshKeyGitCredentialListPath(sshKeyGitCredentialsPath("Spaces-1"), ""))
	require.Equal(t, "/api/platformhub/git-credentials/v2?name=deploy+key&skip=0&take=2147483647",
		sshKeyGitCredentialListPath(platformHubSshKeyGitCredentialsPath(), "deploy key"))
}

func testSshKeyGitCredentialModel() *schemas.PlatformHubSshKeyGitCredentialResourceModel {
	return &schemas.PlatformHubSshKeyGitCredentialResourceModel{
		Name:        types.StringValue("Deploy"),
		Description: types.StringValue("Reads the deployment repository"),
		Username:    types.StringValue("git"),
		PrivateKey:  types.StringValue("PRIVATE"),
		Passphrase:  types.StringNull(),
		KeyName:     types.StringValue("deploy key"),
		RepositoryRestrictions: &schemas.SshKeyGitCredentialRepositoryRestrictionsModel{
			Enabled:             types.BoolValue(true),
			AllowedRepositories: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("git@github.com:org/repo.git")}),
		},
	}
}

func sshKeyCredentialJSON(t *testing.T, value any) map[string]any {
	t.Helper()
	body, err := json.Marshal(value)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(body, &decoded))
	return decoded
}

func TestSshKeyGitCredentialCreateRequest(t *testing.T) {
	body := sshKeyCredentialJSON(t, newSshKeyGitCredentialCreateRequest(testSshKeyGitCredentialModel()))

	require.NotContains(t, body, "Id")
	require.NotContains(t, body, "SetAuthorAsCommitter")
	require.Equal(t, "Deploy", body["Name"])
	require.Equal(t, "Reads the deployment repository", body["Description"])

	details := body["Details"].(map[string]any)
	require.Equal(t, "SshKey", details["Type"])
	require.Equal(t, "git", details["Username"])
	require.Equal(t, "deploy key", details["KeyName"])
	require.Equal(t, map[string]any{"HasValue": true, "Hint": nil, "NewValue": "PRIVATE"}, details["PrivateKey"])
	require.NotContains(t, details, "Passphrase", "an unencrypted key is sent without a passphrase")

	require.Equal(t, map[string]any{"Enabled": true, "AllowedRepositories": []any{"git@github.com:org/repo.git"}}, body["RepositoryRestrictions"])
}

func TestSshKeyGitCredentialRequestSendsPassphraseWithTheKey(t *testing.T) {
	model := testSshKeyGitCredentialModel()
	model.Passphrase = types.StringValue("secret")

	details := sshKeyCredentialJSON(t, newSshKeyGitCredentialModifyRequest("GitCredentials-1", model))["Details"].(map[string]any)
	require.Equal(t, map[string]any{"HasValue": true, "Hint": nil, "NewValue": "secret"}, details["Passphrase"])
}

func TestSshKeyGitCredentialModifyRequestCarriesTheIDAndTheKey(t *testing.T) {
	body := sshKeyCredentialJSON(t, newSshKeyGitCredentialModifyRequest("GitCredentials-9", testSshKeyGitCredentialModel()))

	require.Equal(t, "GitCredentials-9", body["Id"])
	// Octopus rejects a modify whose private key is missing or kept, and the
	// provider cannot know whether the stored key differs, so the key is resent.
	require.Equal(t, "PRIVATE", body["Details"].(map[string]any)["PrivateKey"].(map[string]any)["NewValue"])
}

func TestSshKeyGitCredentialRequestAlwaysSendsRestrictions(t *testing.T) {
	model := testSshKeyGitCredentialModel()
	model.RepositoryRestrictions = nil

	body := sshKeyCredentialJSON(t, newSshKeyGitCredentialModifyRequest("GitCredentials-1", model))
	require.Equal(t, map[string]any{"Enabled": false, "AllowedRepositories": []any{}}, body["RepositoryRestrictions"])
}

// sshKeyGitCredentialResponseJSON is GET /api/Spaces-1/git-credentials/{id}/v2
// as the server writes it: the credential wrapped in GitCredential, the
// private key a SensitiveValue with no value.
const sshKeyGitCredentialResponseJSON = `{
  "GitCredential": {
    "Id": "GitCredentials-4",
    "SpaceId": "Spaces-1",
    "Name": "Deploy",
    "Description": null,
    "Details": {
      "Type": "SshKey",
      "Username": "git",
      "PrivateKey": {"HasValue": true, "NewValue": null},
      "KeyName": null,
      "PrivateKeyFingerprint": "SHA256:abc"
    },
    "RepositoryRestrictions": {"Enabled": true, "AllowedRepositories": ["git@github.com:org/repo.git"]},
    "SetAuthorAsCommitter": false
  }
}`

func TestFlattenSshKeyGitCredentialKeepsTheSecrets(t *testing.T) {
	var response sshKeyGitCredentialByIDResponse
	require.NoError(t, json.Unmarshal([]byte(sshKeyGitCredentialResponseJSON), &response))
	credential, err := requireSshKeyGitCredential("GitCredentials-4", response.GitCredential)
	require.NoError(t, err)

	model := testSshKeyGitCredentialModel()
	model.Passphrase = types.StringValue("secret")
	diags := flattenSshKeyGitCredential(context.Background(), credential, model)
	require.False(t, diags.HasError())

	require.Equal(t, "GitCredentials-4", model.ID.ValueString())
	require.Equal(t, "Deploy", model.Name.ValueString())
	require.Equal(t, "", model.Description.ValueString(), "a null description is the schema default")
	require.Equal(t, "git", model.Username.ValueString())
	require.Equal(t, "", model.KeyName.ValueString(), "a null key name is the schema default")
	require.Equal(t, "SHA256:abc", model.PrivateKeyFingerprint.ValueString())
	require.True(t, model.RepositoryRestrictions.Enabled.ValueBool())
	require.Len(t, model.RepositoryRestrictions.AllowedRepositories.Elements(), 1)

	// Octopus never returns these, so they stay as configured.
	require.Equal(t, "PRIVATE", model.PrivateKey.ValueString())
	require.Equal(t, "secret", model.Passphrase.ValueString())
	require.Equal(t, "Spaces-1", credential.SpaceID)
}

func TestFlattenSshKeyGitCredentialWithoutRestrictions(t *testing.T) {
	model := testSshKeyGitCredentialModel()
	diags := flattenSshKeyGitCredential(context.Background(), &sshKeyGitCredential{
		ID:      "GitCredentials-1",
		Name:    "Deploy",
		Details: &sshKeyGitCredentialDetails{Type: "SshKey"},
	}, model)
	require.False(t, diags.HasError())
	require.False(t, model.RepositoryRestrictions.Enabled.ValueBool())
	require.Empty(t, model.RepositoryRestrictions.AllowedRepositories.Elements())
	require.Equal(t, "", model.Username.ValueString())
}

func TestRequireSshKeyGitCredentialRejectsOtherTypes(t *testing.T) {
	_, err := requireSshKeyGitCredential("GitCredentials-2", &sshKeyGitCredential{
		ID:      "GitCredentials-2",
		Details: &sshKeyGitCredentialDetails{Type: "UsernamePassword"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "UsernamePassword")
	require.Contains(t, err.Error(), "octopusdeploy_git_credential")
	require.False(t, isSshKeyGitCredentialNotFound(err), "a credential of another type is an error, not a vanished resource")

	_, err = requireSshKeyGitCredential("GitCredentials-2", nil)
	require.True(t, isSshKeyGitCredentialNotFound(err))
}

func TestFlattenSshKeyGitCredentialForDataSourceCarriesNoKey(t *testing.T) {
	username := "git"
	value, diags := flattenSshKeyGitCredentialForDataSource(context.Background(), &sshKeyGitCredential{
		ID:      "GitCredentials-1",
		SpaceID: "Spaces-1",
		Name:    "Deploy",
		Details: &sshKeyGitCredentialDetails{Type: "SshKey", Username: &username},
	}, true)
	require.False(t, diags.HasError())

	attributes := value.(types.Object).Attributes()
	require.Equal(t, types.StringValue("Spaces-1"), attributes["space_id"])
	require.Equal(t, types.StringValue("git"), attributes["username"])
	require.NotContains(t, attributes, "private_key")
	require.NotContains(t, attributes, "passphrase")

	platformHubValue, diags := flattenSshKeyGitCredentialForDataSource(context.Background(), &sshKeyGitCredential{
		ID:      "GitCredentials-1",
		Name:    "Deploy",
		Details: &sshKeyGitCredentialDetails{Type: "SshKey"},
	}, false)
	require.False(t, diags.HasError())
	require.NotContains(t, platformHubValue.(types.Object).Attributes(), "space_id")
}

func TestSshKeyGitCredentialFilter(t *testing.T) {
	sshKey := &sshKeyGitCredentialDetails{Type: "SshKey"}
	found := []*sshKeyGitCredential{
		{ID: "GitCredentials-1", Name: "Deploy key", Details: sshKey},
		{ID: "GitCredentials-2", Name: "deploy KEY archive", Details: sshKey},
		{ID: "GitCredentials-3", Name: "Build", Details: sshKey},
		{ID: "GitCredentials-4", Name: "Deploy key", Details: &sshKeyGitCredentialDetails{Type: "UsernamePassword"}},
	}

	require.Len(t, sshKeyGitCredentialFilter{}.apply(found), 3, "username/password credentials are never returned")

	exact := sshKeyGitCredentialFilter{Name: "DEPLOY KEY"}.apply(found)
	require.Len(t, exact, 1)
	require.Equal(t, "GitCredentials-1", exact[0].ID)

	require.Len(t, sshKeyGitCredentialFilter{PartialName: "key"}.apply(found), 2)

	byID := sshKeyGitCredentialFilter{IDs: []string{"GitCredentials-3", "GitCredentials-4"}}.apply(found)
	require.Len(t, byID, 1)
	require.Equal(t, "GitCredentials-3", byID[0].ID)

	paged := sshKeyGitCredentialFilter{Skip: 1, Take: 1}.apply(found)
	require.Len(t, paged, 1)
	require.Equal(t, "GitCredentials-2", paged[0].ID)
	require.Empty(t, sshKeyGitCredentialFilter{Skip: 5}.apply(found))

	require.Equal(t, "", sshKeyGitCredentialFilter{}.serverName())
	require.Equal(t, "Deploy", sshKeyGitCredentialFilter{Name: "Deploy"}.serverName())
	require.Equal(t, "dep", sshKeyGitCredentialFilter{Name: "Deploy", PartialName: "dep"}.serverName())
}

func TestSshKeyGitCredentialUsernameRemovedRequiresReplace(t *testing.T) {
	check := func(state types.String, plan types.String) bool {
		resp := &stringplanmodifier.RequiresReplaceIfFuncResponse{}
		schemas.SshKeyGitCredentialUsernameRemoved(context.Background(), planmodifier.StringRequest{
			Path:       path.Root("username"),
			StateValue: state,
			PlanValue:  plan,
		}, resp)
		return resp.RequiresReplace
	}

	require.True(t, check(types.StringValue("git"), types.StringValue("")))
	require.False(t, check(types.StringValue("git"), types.StringValue("deploy")))
	require.False(t, check(types.StringValue(""), types.StringValue("git")))
	require.False(t, check(types.StringNull(), types.StringValue("")), "creation is not a replacement")
	require.False(t, check(types.StringValue("git"), types.StringUnknown()))
}
