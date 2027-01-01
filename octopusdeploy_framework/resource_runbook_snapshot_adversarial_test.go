package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	testresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// The snapshot the mock server holds, with both a package selection and a Git
// selection, which is what a snapshot of a runbook with both kinds of step
// carries.
const runbookSnapshotAdversarialSnapshot = `{
  "Id": "RunbookSnapshots-1",
  "Name": "Maintenance",
  "Notes": "",
  "RunbookId": "Runbooks-1",
  "ProjectId": "Projects-1",
  "SpaceId": "Spaces-1",
  "Assembled": "2026-12-21T02:11:27.229+00:00",
  "FrozenRunbookProcessId": "RunbookProcess-Runbooks-1-s-0-ZMHSK",
  "FrozenProjectVariableSetId": "variableset-Projects-1-s-0-N5LG4",
  "ProjectVariableSetSnapshotId": "variableset-Projects-1-s-0-N5LG4",
  "LibraryVariableSetSnapshotIds": [],
  "SelectedPackages": [
    {"ActionName": "Deploy the tool", "PackageReferenceName": "Acme.Tool", "StepName": "Deploy", "Version": "2.0.0"}
  ],
  "SelectedGitResources": [
    {"ActionName": "Run the script", "GitResourceReferenceName": "Scripts", "GitReferenceResource": {"GitRef": "main", "GitCommit": "abc123"}}
  ]
}`

func runbookSnapshotAdversarialServer(t *testing.T, putBody *[]byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/Spaces-1/runbookSnapshots/RunbookSnapshots-1":
			_, _ = w.Write([]byte(runbookSnapshotAdversarialSnapshot))
		case "PUT /api/Spaces-1/runbookSnapshots/RunbookSnapshots-1":
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			*putBody = body
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(runbookSnapshotAdversarialSnapshot))
		case "DELETE /api/Spaces-1/runbookSnapshots/RunbookSnapshots-1":
			// The snapshot is already gone, which is what Octopus answers
			// when a runbook deletion took it with it.
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ErrorMessage":"Resource is not found or it doesn't exist in the current space context."}`))
		default:
			_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func runbookSnapshotAdversarialResource(t *testing.T, server *httptest.Server) (*runbookSnapshotResource, resource.SchemaResponse) {
	t.Helper()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	snapshots := &runbookSnapshotResource{Config: config}
	var schema resource.SchemaResponse
	snapshots.Schema(context.Background(), resource.SchemaRequest{}, &schema)
	return snapshots, schema
}

// runbookSnapshotAdversarialPlan builds a plan for the snapshot, with the
// given selections or unknown selections.
func runbookSnapshotAdversarialPlan(schema resource.SchemaResponse, selectedPackages, selectedGitResources any) tfsdk.Plan {
	objectType := schema.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	values["id"] = tftypes.NewValue(tftypes.String, "RunbookSnapshots-1")
	values["space_id"] = tftypes.NewValue(tftypes.String, "Spaces-1")
	values["project_id"] = tftypes.NewValue(tftypes.String, "Projects-1")
	values["runbook_id"] = tftypes.NewValue(tftypes.String, "Runbooks-1")
	values["name"] = tftypes.NewValue(tftypes.String, "Maintenance window")
	values["selected_packages"] = runbookSnapshotAdversarialList(objectType.AttributeTypes["selected_packages"], selectedPackages)
	values["selected_git_resources"] = runbookSnapshotAdversarialList(objectType.AttributeTypes["selected_git_resources"], selectedGitResources)
	return tfsdk.Plan{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, values)}
}

func runbookSnapshotAdversarialList(listType tftypes.Type, selection any) tftypes.Value {
	if selection == tftypes.UnknownValue {
		return tftypes.NewValue(listType, tftypes.UnknownValue)
	}
	elementType := listType.(tftypes.List).ElementType.(tftypes.Object)
	elements := []tftypes.Value{}
	for _, element := range selection.([]map[string]any) {
		attributes := map[string]tftypes.Value{}
		for name, attributeType := range elementType.AttributeTypes {
			attributes[name] = tftypes.NewValue(attributeType, element[name])
		}
		elements = append(elements, tftypes.NewValue(elementType, attributes))
	}
	return tftypes.NewValue(listType, elements)
}

func runbookSnapshotAdversarialState(schema resource.SchemaResponse) tfsdk.State {
	objectType := schema.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	values["id"] = tftypes.NewValue(tftypes.String, "RunbookSnapshots-1")
	values["space_id"] = tftypes.NewValue(tftypes.String, "Spaces-1")
	return tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, values)}
}

// The modify endpoint replaces the package and Git selections with what it is
// given, so an update that omitted them would drop the Git selection of a
// snapshot of a runbook with a Git step. The update sends both back.
func TestRunbookSnapshotUpdateEchoesPackageAndGitSelections(t *testing.T) {
	var putBody []byte
	server := runbookSnapshotAdversarialServer(t, &putBody)
	snapshots, schema := runbookSnapshotAdversarialResource(t, server)

	plan := runbookSnapshotAdversarialPlan(schema,
		[]map[string]any{{"action_name": "Deploy the tool", "package_reference_name": "Acme.Tool", "step_name": "Deploy", "version": "2.0.0"}},
		[]map[string]any{{"action_name": "Run the script", "git_resource_reference_name": "Scripts", "git_ref": "main", "git_commit": "abc123"}},
	)

	updated := resource.UpdateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(context.Background()), nil)}}
	snapshots.Update(context.Background(), resource.UpdateRequest{
		Plan:  plan,
		State: runbookSnapshotAdversarialState(schema),
	}, &updated)
	require.False(t, updated.Diagnostics.HasError(), "%v", updated.Diagnostics)

	var sent map[string]any
	require.NoError(t, json.Unmarshal(putBody, &sent))
	require.Contains(t, sent, "SelectedGitResources")
	gitResources, ok := sent["SelectedGitResources"].([]any)
	require.True(t, ok, "the update dropped the Git selections: %s", putBody)
	require.Len(t, gitResources, 1)
	require.Equal(t, "abc123", gitResources[0].(map[string]any)["GitReferenceResource"].(map[string]any)["GitCommit"])
	require.Len(t, sent["SelectedPackages"].([]any), 1)
}

// When the plan does not know the selections, the update reads the snapshot
// first so the selections it already runs with are sent back rather than
// dropped.
func TestRunbookSnapshotUpdateWithUnknownSelectionsRefetches(t *testing.T) {
	var putBody []byte
	server := runbookSnapshotAdversarialServer(t, &putBody)
	snapshots, schema := runbookSnapshotAdversarialResource(t, server)

	plan := runbookSnapshotAdversarialPlan(schema, tftypes.UnknownValue, tftypes.UnknownValue)
	updated := resource.UpdateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(context.Background()), nil)}}
	snapshots.Update(context.Background(), resource.UpdateRequest{
		Plan:  plan,
		State: runbookSnapshotAdversarialState(schema),
	}, &updated)
	require.False(t, updated.Diagnostics.HasError(), "%v", updated.Diagnostics)

	var sent map[string]any
	require.NoError(t, json.Unmarshal(putBody, &sent))
	require.Len(t, sent["SelectedPackages"].([]any), 1)
	require.Len(t, sent["SelectedGitResources"].([]any), 1)
}

// Deleting a snapshot that is already gone, for example because its runbook
// was deleted, is a success: the resource is gone either way.
func TestRunbookSnapshotDeleteOfMissingSnapshotIsSuccess(t *testing.T) {
	var putBody []byte
	server := runbookSnapshotAdversarialServer(t, &putBody)
	snapshots, schema := runbookSnapshotAdversarialResource(t, server)

	removed := resource.DeleteResponse{State: tfsdk.State{Schema: schema.Schema, Raw: runbookSnapshotAdversarialState(schema).Raw.Copy()}}
	snapshots.Delete(context.Background(), resource.DeleteRequest{State: runbookSnapshotAdversarialState(schema)}, &removed)
	require.False(t, removed.Diagnostics.HasError(), "%v", removed.Diagnostics)
}

// A padded or blank name is stored trimmed or refused by Octopus, and a
// padded or blank project or runbook ID names nothing, so all of them are
// refused while planning rather than failing at apply.
func TestAccRunbookSnapshotRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	config := func(attributes ...string) string {
		return fmt.Sprintf(`
provider "octopusdeploy" {
  address = %q
  api_key = %q
}

resource "octopusdeploy_runbook_snapshot" "test" {
  %s
}
`, os.Getenv("OCTOPUS_URL"), os.Getenv("OCTOPUS_APIKEY"), strings.Join(attributes, "\n  "))
	}
	base := []string{`project_id = "Projects-1"`, `runbook_id = "Runbooks-1"`, `name = "Maintenance"`}
	for name, test := range map[string]struct {
		attributes []string
		message    string
	}{
		"padded name":    {append(base[:2], `name = " Maintenance "`), `white\s+space`},
		"blank name":     {append(base[:2], `name = "   "`), `must not be blank`},
		"empty name":     {append(base[:2], `name = ""`), `must not be blank`},
		"padded project": {append([]string{`project_id = " Projects-1"`, `runbook_id = "Runbooks-1"`}, `name = "Maintenance"`), `white\s+space`},
		"blank project":  {append([]string{`project_id = ""`, `runbook_id = "Runbooks-1"`}, `name = "Maintenance"`), `must not be blank`},
		"padded runbook": {append([]string{`project_id = "Projects-1"`, `runbook_id = "Runbooks-1 "`}, `name = "Maintenance"`), `white\s+space`},
		"blank runbook":  {append([]string{`project_id = "Projects-1"`, `runbook_id = "   "`}, `name = "Maintenance"`), `must not be blank`},
	} {
		t.Run(name, func(t *testing.T) {
			testresource.Test(t, testresource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []testresource.TestStep{
					{
						PlanOnly:    true,
						Config:      config(test.attributes...),
						ExpectError: regexp.MustCompile(test.message),
					},
				},
			})
		})
	}
}
