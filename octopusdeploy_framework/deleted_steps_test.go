package octopusdeploy_framework

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// fakeProcessConfig answers a process with the steps "b" and "a" and the unlisted "x". Step "a" has the children "c2",
// "c1" and the unlisted "cx" after its embedded action. The built-in feed of the space is Feeds-1029.
func fakeProcessConfig(t *testing.T) *Config {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body := `{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],
			"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`
		switch path := strings.ToLower(r.URL.Path); {
		case strings.Contains(path, "/feature-toggles"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(path, "/feeds"):
			body = `{"Items":[{"Id":"Feeds-1029","FeedType":"BuiltIn"},{"Id":"Feeds-7","FeedType":"NuGet"}]}`
		case strings.Contains(path, "/deploymentprocesses"):
			body = `{"Id":"deploymentprocess-Projects-1","ProjectId":"Projects-1","SpaceId":"Spaces-1","Steps":[
				{"Id":"b","Name":"b","Actions":[{"Id":"b0","Name":"b"}]},
				{"Id":"a","Name":"a","Actions":[{"Id":"a0","Name":"a"},{"Id":"c2","Name":"c2"},{"Id":"c1","Name":"c1"},{"Id":"cx","Name":"cx"}]},
				{"Id":"x","Name":"x","Actions":[{"Id":"x0","Name":"x"}]}]}`
		case strings.HasSuffix(path, "/projects/projects-1"):
			body = `{"Id":"Projects-1","Name":"p","SpaceId":"Spaces-1","LifecycleId":"Lifecycles-1","ProjectGroupId":"ProjectGroups-1","DeploymentProcessId":"deploymentprocess-Projects-1"}`
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	return config
}

func readOrder(t *testing.T, r resource.Resource, model any) *resource.ReadResponse {
	t.Helper()
	ctx := context.Background()
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	require.Empty(t, state.Set(ctx, model).Errors())
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: schema.Schema, Raw: state.Raw.Copy()}}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	require.Empty(t, resp.Diagnostics.Errors())
	return resp
}

func orderedIDs(ids ...string) types.List {
	values := make([]attr.Value, 0, len(ids))
	for _, id := range ids {
		values = append(values, types.StringValue(id))
	}
	return types.ListValueMust(types.StringType, values)
}

// A read that failed for a deleted step failed every plan, so nothing could create the step again.
func TestStepsOrderReadKeepsWhatIsLeft(t *testing.T) {
	config := fakeProcessConfig(t)
	for name, test := range map[string]struct {
		configured, want types.List
		warnings         int
	}{
		"nothing deleted": {orderedIDs("b", "a"), orderedIDs("b", "a"), 0},
		"one deleted":     {orderedIDs("gone", "a"), orderedIDs("a"), 1},
		"moved as well":   {orderedIDs("a", "gone", "b"), orderedIDs("b", "a"), 1},
		"all deleted":     {orderedIDs("gone", "gone too"), orderedIDs(), 1},
	} {
		t.Run(name, func(t *testing.T) {
			resp := readOrder(t, &processStepsOrderResource{Config: config}, &schemas.ProcessStepsOrderResourceModel{
				SpaceID: types.StringValue("Spaces-1"), ProcessID: types.StringValue("deploymentprocess-Projects-1"), Steps: test.configured,
			})
			var got schemas.ProcessStepsOrderResourceModel
			require.Empty(t, resp.State.Get(context.Background(), &got).Errors())
			require.Equal(t, test.want, got.Steps)
			require.Equal(t, test.warnings, resp.Diagnostics.WarningsCount())
		})
	}
}

func TestChildStepsOrderReadKeepsWhatIsLeft(t *testing.T) {
	config := fakeProcessConfig(t)
	for name, test := range map[string]struct {
		configured, want types.List
		warnings         int
	}{
		"nothing deleted": {orderedIDs("c2", "c1"), orderedIDs("c2", "c1"), 0},
		"one deleted":     {orderedIDs("gone", "c1"), orderedIDs("c1"), 1},
		"all deleted":     {orderedIDs("gone"), orderedIDs(), 1},
	} {
		t.Run(name, func(t *testing.T) {
			model := &schemas.ProcessChildStepsOrderResourceModel{
				SpaceID: types.StringValue("Spaces-1"), ProcessID: types.StringValue("deploymentprocess-Projects-1"),
				ParentID: types.StringValue("a"), Children: test.configured,
			}
			model.ID = types.StringValue("a")
			resp := readOrder(t, &processChildStepsOrderResource{Config: config}, model)
			var got schemas.ProcessChildStepsOrderResourceModel
			require.Empty(t, resp.State.Get(context.Background(), &got).Errors())
			require.Equal(t, test.want, got.Children)
			require.Equal(t, test.warnings, resp.Diagnostics.WarningsCount())
		})
	}
}

// Only some spaces call their built-in feed feeds-builtin, and the packages of every other space were refused.
func TestAutoCreateReleaseRecognisesTheBuiltInFeedOfTheSpace(t *testing.T) {
	r := &projectAutoCreateReleaseResource{Config: fakeProcessConfig(t)}
	for feedID, want := range map[string]bool{"feeds-builtin": true, "Feeds-1029": true, "feeds-1029": true, "Feeds-7": false, "Feeds-8": false} {
		require.Equal(t, want, r.isBuiltInFeed(context.Background(), "Spaces-1", feedID), feedID)
	}
}
