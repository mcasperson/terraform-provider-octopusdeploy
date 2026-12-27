package octopusdeploy_framework

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// Octopus creates the flag and then fails to enable it by default. Octopus only finds a flag through its project, so without
// the project in the state the next refresh got a 404 and dropped the flag from the state, and it stayed behind in Octopus.
func TestFeatureFlagCanBeReadAndDeletedAfterAFailedCreate(t *testing.T) {
	const flagPath = "/api/Spaces-1/projects/Projects-1/feature-flags/FeatureFlags-1/v2"
	const flag = `{"Id":"FeatureFlags-1","SpaceId":"Spaces-1","ProjectId":"Projects-1","Name":"Flag","Slug":"flag","Environments":[]}`
	deleted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /api/Spaces-1/projects/Projects-1/feature-flags/v2":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(flag))
		case "PUT " + flagPath:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ErrorMessage":"injected failure"}`))
		case "GET " + flagPath:
			_, _ = w.Write([]byte(flag))
		case "DELETE " + flagPath:
			deleted = true
		default:
			if !strings.Contains(r.URL.Path, "feature-flags") {
				_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ErrorMessage":"The resource you requested was not found."}`))
		}
	}))
	t.Cleanup(server.Close)
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	flags := &featureFlagResource{Config: config}

	var schema resource.SchemaResponse
	flags.Schema(t.Context(), resource.SchemaRequest{}, &schema)
	objectType := schema.Schema.Type().TerraformType(t.Context()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	values["name"] = tftypes.NewValue(tftypes.String, "Flag")
	values["project_id"] = tftypes.NewValue(tftypes.String, "Projects-1")
	values["default_is_enabled"] = tftypes.NewValue(tftypes.Bool, true)

	created := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, nil)}}
	flags.Create(t.Context(), resource.CreateRequest{Plan: tfsdk.Plan{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, values)}}, &created)
	require.Len(t, created.Diagnostics.Errors(), 1)
	require.Contains(t, created.Diagnostics.Errors()[0].Detail(), "injected failure")

	read := resource.ReadResponse{State: created.State}
	flags.Read(t.Context(), resource.ReadRequest{State: created.State}, &read)
	require.False(t, read.Diagnostics.HasError(), "%v", read.Diagnostics)
	require.False(t, read.State.Raw.IsNull(), "the refresh dropped the flag from the state")
	var state schemas.FeatureFlagResourceModel
	require.False(t, read.State.Get(t.Context(), &state).HasError())
	require.Equal(t, "FeatureFlags-1", state.GetID())

	removed := resource.DeleteResponse{State: read.State}
	flags.Delete(t.Context(), resource.DeleteRequest{State: read.State}, &removed)
	require.False(t, removed.Diagnostics.HasError(), "%v", removed.Diagnostics)
	require.True(t, deleted)
}
