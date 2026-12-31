package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func gitHubTestStringSet(values ...string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func gitHubTestSetValues(set types.Set) []string {
	values := expandStringSetOrEmpty(set)
	sort.Strings(values)
	return values
}

// repository_ids is the union of the repositories the installation can see and
// those it can no longer see; both are stored on the connection.
func TestFlattenGitHubConnectionRepositoryIDsIncludeUnknownRepositories(t *testing.T) {
	model := schemas.PlatformHubGitHubConnectionResourceModel{
		InstallationID: types.StringValue("42"),
		RepositoryIDs:  gitHubTestStringSet("100", "200"),
	}
	connection := &gitHubConnection{
		ID:                  "GitHubAppConnections-1",
		Status:              "Connected",
		Installation:        &gitHubInstallation{InstallationID: "42", AccountLogin: "octo-org", AccountType: "Organization"},
		Repositories:        []*gitHubRepository{{RepositoryID: "200", RepositoryName: "zeta"}, {RepositoryID: "300", RepositoryName: "Alpha"}},
		UnknownRepositories: []*gitHubUnknownRepository{{RepositoryID: "100"}},
	}

	if diags := flattenGitHubConnection(context.Background(), connection, &model); diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}

	if got, want := gitHubTestSetValues(model.RepositoryIDs), []string{"100", "200", "300"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("repository_ids = %v, want %v", got, want)
	}
	if got := len(model.Repositories.Elements()); got != 2 {
		t.Fatalf("repositories has %d elements, want 2", got)
	}
	first := model.Repositories.Elements()[0].(types.Object).Attributes()["repository_name"].(types.String).ValueString()
	if first != "Alpha" {
		t.Fatalf("repositories are not ordered by name: first is %q", first)
	}
	if model.AccountLogin.ValueString() != "octo-org" || model.Status.ValueString() != "Connected" {
		t.Fatalf("account_login/status = %q/%q", model.AccountLogin.ValueString(), model.Status.ValueString())
	}
}

// When Octopus cannot reach GitHub it answers no repositories at all; the
// configured IDs are kept so an outage is not planned as a change.
func TestFlattenGitHubConnectionKeepsConfiguredRepositoriesWhenGitHubIsUnreachable(t *testing.T) {
	model := schemas.PlatformHubGitHubConnectionResourceModel{
		InstallationID: types.StringValue("42"),
		RepositoryIDs:  gitHubTestStringSet("100"),
	}
	message := "The installation could not be found"
	connection := &gitHubConnection{ID: "GitHubAppConnections-1", Status: "Disconnected", StatusUserMessage: &message}

	if diags := flattenGitHubConnection(context.Background(), connection, &model); diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}
	if got := gitHubTestSetValues(model.RepositoryIDs); len(got) != 1 || got[0] != "100" {
		t.Fatalf("repository_ids = %v, want the configured [100]", got)
	}
	if model.InstallationID.ValueString() != "42" {
		t.Fatalf("installation_id = %q, want the configured 42", model.InstallationID.ValueString())
	}
	if model.StatusMessage.ValueString() != message {
		t.Fatalf("status_message = %q", model.StatusMessage.ValueString())
	}
}

func TestFlattenGitHubConnectionKeepsConfiguredWhitespace(t *testing.T) {
	model := schemas.PlatformHubGitHubConnectionResourceModel{
		InstallationID: types.StringValue(" 42 "),
		RepositoryIDs:  gitHubTestStringSet(" 100"),
	}
	connection := &gitHubConnection{
		ID:           "GitHubAppConnections-1",
		Installation: &gitHubInstallation{InstallationID: "42"},
		Repositories: []*gitHubRepository{{RepositoryID: "100", RepositoryName: "repo"}},
	}

	flattenGitHubConnection(context.Background(), connection, &model)
	if model.InstallationID.ValueString() != " 42 " {
		t.Fatalf("installation_id = %q, want the configured spelling", model.InstallationID.ValueString())
	}
	if got := expandStringSetOrEmpty(model.RepositoryIDs); len(got) != 1 || got[0] != " 100" {
		t.Fatalf("repository_ids = %q, want the configured spelling", got)
	}
}

func TestGitHubConnectionRequestTrimsIDs(t *testing.T) {
	ids := expandGitHubRepositoryIDs(gitHubTestStringSet(" 100 ", "200"))
	sort.Strings(ids)
	if len(ids) != 2 || ids[0] != "100" || ids[1] != "200" {
		t.Fatalf("ids = %q", ids)
	}
}

func TestGitHubConnectionFilter(t *testing.T) {
	connections := []*gitHubConnectionSummary{{ID: "GitHubAppConnections-1"}, {ID: "GitHubAppConnections-2"}, nil, {ID: "GitHubAppConnections-3"}}

	if got := (gitHubConnectionFilter{IDs: []string{"githubappconnections-3"}}).apply(connections); len(got) != 1 || got[0].ID != "GitHubAppConnections-3" {
		t.Fatalf("ids filter returned %v", got)
	}
	if got := (gitHubConnectionFilter{Skip: 1, Take: 1}).apply(connections); len(got) != 1 || got[0].ID != "GitHubAppConnections-2" {
		t.Fatalf("paging returned %v", got)
	}
	if got := (gitHubConnectionFilter{Skip: 3}).apply(connections); len(got) != 0 {
		t.Fatalf("skip past the end returned %v", got)
	}
}

func TestFlattenGitHubConnectionSummaryWithoutInstallation(t *testing.T) {
	value, diags := flattenGitHubConnectionSummary(&gitHubConnectionSummary{ID: "GitHubAppConnections-1"})
	if diags.HasError() {
		t.Fatalf("flatten failed: %v", diags)
	}
	attributes := value.(types.Object).Attributes()
	if attributes["installation_id"].(types.String).ValueString() != "" || attributes["status"].(types.String).ValueString() != "" {
		t.Fatalf("unexpected attributes: %v", attributes)
	}
}

// Octopus parses the installation ID with long.TryParse and stores the
// normalized text, so an ID it would rewrite, or refuse at apply, must be
// refused while planning instead of ending in an inconsistent result.
func TestGitHubInstallationIDValidator(t *testing.T) {
	for name, test := range map[string]struct {
		value   types.String
		wantErr bool
	}{
		"plain":               {types.StringValue("42"), false},
		"padded":              {types.StringValue(" 42 "), false},
		"zero":                {types.StringValue("0"), false},
		"max int64":           {types.StringValue("9223372036854775807"), false},
		"null":                {types.StringNull(), false},
		"unknown":             {types.StringUnknown(), false},
		"empty":               {types.StringValue(""), true},
		"whitespace only":     {types.StringValue("  "), true},
		"leading zero":        {types.StringValue("042"), true},
		"all zeros":           {types.StringValue("0000"), true},
		"padded leading zero": {types.StringValue(" 0042 "), true},
		"above int64":         {types.StringValue("9223372036854775808"), true},
		"far above int64":     {types.StringValue("99999999999999999999"), true},
		"not numeric":         {types.StringValue("abc"), true},
		"signed":              {types.StringValue("-42"), true},
	} {
		t.Run(name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			schemas.GitHubInstallationIDValidator().ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("installation_id"),
				ConfigValue: test.value,
			}, resp)
			if resp.Diagnostics.HasError() != test.wantErr {
				t.Fatalf("ValidateString(%q) errors = %v, want %v", test.value, resp.Diagnostics.HasError(), test.wantErr)
			}
		})
	}
}

func TestGitHubRepositoryIDsValidator(t *testing.T) {
	for name, test := range map[string]struct {
		values  []string
		wantErr bool
	}{
		"plain":                {[]string{"100", "200"}, false},
		"padded":               {[]string{" 100 ", "200"}, false},
		"zero":                 {[]string{"0"}, false},
		"max int64":            {[]string{"9223372036854775807"}, false},
		"blank":                {[]string{""}, true},
		"whitespace only":      {[]string{"  "}, true},
		"leading zero":         {[]string{"0100"}, true},
		"all zeros":            {[]string{"0000"}, true},
		"above int64":          {[]string{"9223372036854775808"}, true},
		"not numeric":          {[]string{"abc"}, true},
		"signed":               {[]string{"-1"}, true},
		"duplicate after trim": {[]string{"100", " 100 "}, true},
	} {
		t.Run(name, func(t *testing.T) {
			resp := &validator.SetResponse{}
			schemas.GitHubRepositoryIDsValidator().ValidateSet(context.Background(), validator.SetRequest{
				Path:        path.Root("repository_ids"),
				ConfigValue: gitHubTestStringSet(test.values...),
			}, resp)
			if resp.Diagnostics.HasError() != test.wantErr {
				t.Fatalf("ValidateSet(%v) errors = %v, want %v", test.values, resp.Diagnostics.HasError(), test.wantErr)
			}
		})
	}
}

// The Platform Hub resource imports only the bare canonical ID; a
// space-qualified, padded, lower-case or leading-zero ID would 404 on read.
func TestPlatformHubGitHubConnectionImportStateRefusesNonCanonicalIDs(t *testing.T) {
	for name, test := range map[string]struct {
		id      string
		wantErr bool
	}{
		"canonical":       {"GitHubAppConnections-1", false},
		"zero":            {"GitHubAppConnections-0", false},
		"space qualified": {"Spaces-1:GitHubAppConnections-1", true},
		"padded":          {" GitHubAppConnections-1 ", true},
		"lower case":      {"githubappconnections-1", true},
		"leading zero":    {"GitHubAppConnections-01", true},
		"non numeric":     {"GitHubAppConnections-abc", true},
		"empty":           {"", true},
	} {
		t.Run(name, func(t *testing.T) {
			schema := schemas.PlatformHubGitHubConnectionSchema{}.GetResourceSchema()
			objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
			values := map[string]tftypes.Value{}
			for attribute, attributeType := range objectType.AttributeTypes {
				values[attribute] = tftypes.NewValue(attributeType, nil)
			}
			resp := &frameworkresource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, values)}}
			(&platformHubGitHubConnectionResource{}).ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: test.id}, resp)
			if resp.Diagnostics.HasError() != test.wantErr {
				t.Fatalf("ImportState(%q) errors = %v, want %v", test.id, resp.Diagnostics.HasError(), test.wantErr)
			}
			if !test.wantErr {
				var importedID types.String
				diags := resp.State.GetAttribute(context.Background(), path.Root("id"), &importedID)
				require.False(t, diags.HasError())
				require.Equal(t, test.id, importedID.ValueString())
			}
		})
	}
}

// The space-scoped resource imports a bare ID in the provider's space, or
// <space-id>:<id>, like the other space-scoped resources.
func TestGitHubConnectionImportStateParsesTheIdentifier(t *testing.T) {
	for name, test := range map[string]struct {
		id         string
		importedID string
		spaceID    string
		wantErr    bool
	}{
		"bare id":     {"GitHubAppConnections-1", "GitHubAppConnections-1", "", false},
		"composite":   {"Spaces-2:GitHubAppConnections-1", "GitHubAppConnections-1", "Spaces-2", false},
		"empty space": {"Spaces-2:", "", "", true},
		"empty id":    {":GitHubAppConnections-1", "", "", true},
		"extra colon": {"Spaces-2:GitHubAppConnections-1:x", "", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			schema := schemas.GitHubConnectionSchema{}.GetResourceSchema()
			objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
			values := map[string]tftypes.Value{}
			for attribute, attributeType := range objectType.AttributeTypes {
				values[attribute] = tftypes.NewValue(attributeType, nil)
			}
			resp := &frameworkresource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, values)}}
			(&gitHubConnectionResource{}).ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: test.id}, resp)

			if test.wantErr {
				require.True(t, resp.Diagnostics.HasError())
				return
			}
			require.False(t, resp.Diagnostics.HasError())
			var importedID, importedSpace types.String
			diags := resp.State.GetAttribute(context.Background(), path.Root("id"), &importedID)
			diags.Append(resp.State.GetAttribute(context.Background(), path.Root("space_id"), &importedSpace)...)
			require.False(t, diags.HasError())
			require.Equal(t, test.importedID, importedID.ValueString())
			require.Equal(t, test.spaceID, importedSpace.ValueString())
		})
	}
}

// A read-back that fails after the create must not orphan the connection: the
// identity is recorded before the read, so Terraform knows the entity and
// replaces it in the next apply.
func TestCreateGitHubConnectionRecordsTheEntityBeforeTheReadBack(t *testing.T) {
	ctx := context.Background()
	var recorded string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/Spaces-1/github/connections":
			require.Equal(t, http.MethodPost, r.Method)
			_, _ = fmt.Fprint(w, `"GitHubAppConnections-7"`)
		case "/api/Spaces-1/github/connections/GitHubAppConnections-7":
			require.Equal(t, http.MethodGet, r.Method)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprint(w, `{"ErrorMessage":"boom"}`)
		default:
			_, _ = fmt.Fprint(w, `{}`)
		}
	}))
	t.Cleanup(server.Close)

	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
	require.Empty(t, config.SetOctopus(ctx).Errors())

	model := &schemas.PlatformHubGitHubConnectionResourceModel{
		InstallationID: types.StringValue("123456"),
		RepositoryIDs:  gitHubTestStringSet("1001"),
	}
	diags := createGitHubConnection(ctx, config.Client, spaceGitHubConnectionAPI("Spaces-1"), model, func(id string) {
		recorded = id
	})

	require.True(t, diags.HasError())
	require.Equal(t, "GitHubAppConnections-7", recorded, "the create must record the identity before the read-back")
	require.Equal(t, "GitHubAppConnections-7", model.ID.ValueString())
}

// Octopus answers 404 for every GitHub connection endpoint while the server's
// GitHub App is disabled, so a 404 alone does not mean the connection is gone.
func TestGitHubAppHiddenMessage(t *testing.T) {
	for name, test := range map[string]struct {
		status     int
		body       string
		wantHidden bool
	}{
		"disabled":         {http.StatusOK, `{"IsGitHubAppEnabled":false}`, true},
		"enabled":          {http.StatusOK, `{"IsGitHubAppEnabled":true}`, false},
		"probe fails":      {http.StatusInternalServerError, `{"ErrorMessage":"boom"}`, true},
		"endpoint missing": {http.StatusNotFound, `{"ErrorMessage":"not found"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path != "/api/featuresconfiguration" {
					_, _ = fmt.Fprint(w, `{}`)
					return
				}
				w.WriteHeader(test.status)
				_, _ = fmt.Fprint(w, test.body)
			}))
			t.Cleanup(server.Close)

			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(context.Background()).Errors())

			message, hidden := gitHubAppHiddenMessage(context.Background(), config.Client)
			require.Equal(t, test.wantHidden, hidden)
			if test.wantHidden {
				require.NotEmpty(t, message)
			} else {
				require.Empty(t, message)
			}
		})
	}
}

// A delete whose 404 the disabled GitHub App explains must not report success
// and orphan the connection; one the server answers for a connection it does
// not hold must.
func TestDeleteGitHubConnectionOnlyForgivesAnExplained404(t *testing.T) {
	for name, test := range map[string]struct {
		featureStatus int
		featureBody   string
		wantErr       bool
	}{
		"disabled GitHub App explains the 404":            {http.StatusOK, `{"IsGitHubAppEnabled":false}`, true},
		"enabled GitHub App means the connection is gone": {http.StatusOK, `{"IsGitHubAppEnabled":true}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/Spaces-1/github/connections/GitHubAppConnections-7":
					require.Equal(t, http.MethodDelete, r.Method)
					w.WriteHeader(http.StatusNotFound)
					_, _ = fmt.Fprint(w, `{"ErrorMessage":"not found"}`)
				case "/api/featuresconfiguration":
					w.WriteHeader(test.featureStatus)
					_, _ = fmt.Fprint(w, test.featureBody)
				}
			}))
			t.Cleanup(server.Close)

			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(context.Background()).Errors())

			diags := deleteGitHubConnection(context.Background(), config.Client, spaceGitHubConnectionAPI("Spaces-1"), "GitHubAppConnections-7")
			require.Equal(t, test.wantErr, diags.HasError())
		})
	}
}
