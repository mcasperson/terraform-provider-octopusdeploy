package octopusdeploy_framework

import (
	"context"
	"sort"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
