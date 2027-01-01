package octopusdeploy_framework

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// Attributes whose value has to look like the real thing before the resource sends a request.
var readFailureAttributes = map[string]map[string]string{
	"octopusdeploy_tag":                           {"id": "TagSets-999999/Tags-999999"},
	"octopusdeploy_tenant_project":                {"id": "Spaces-999999:Tenants-999999:Projects-999999"},
	"octopusdeploy_deployment_freeze_project":     {"id": "DeploymentFreezes-999999:Projects-999999"},
	"octopusdeploy_deployment_freeze_tenant":      {"id": "DeploymentFreezes-999999:Tenants-999999:Projects-999999:Environments-999999"},
	"octopusdeploy_built_in_rate_limiting_policy": {"slug": "anon", "policy": "anon"},
	"octopusdeploy_project_auto_create_release":   {"deployment_process_id": "deploymentprocess-Projects-999999"},
}

// Resources that never read anything from Octopus.
var readFailureNoRequest = map[string]bool{
	"octopusdeploy_tentacle_certificate": true,
}

// readMissingResource calls Read with a state that names an entity that does not exist, and answers the type name of the
// resource together with the response.
func readMissingResource(t *testing.T, r resource.Resource, config *Config, spaceID string) (string, *resource.ReadResponse) {
	t.Helper()
	ctx := context.Background()

	var metadata resource.MetadataResponse
	r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "octopusdeploy"}, &metadata)
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	if configurable, ok := r.(resource.ResourceWithConfigure); ok {
		var configured resource.ConfigureResponse
		configurable.Configure(ctx, resource.ConfigureRequest{ProviderData: config}, &configured)
		require.Empty(t, configured.Diagnostics.Errors(), metadata.TypeName)
	}

	objectType := schema.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		var value any
		switch {
		case !attributeType.Is(tftypes.String):
			// A nested object the model does not hold as a nullable type
			if object, ok := attributeType.(tftypes.Object); ok && metadata.TypeName == "octopusdeploy_built_in_trigger" {
				nested := map[string]tftypes.Value{}
				for nestedName, nestedType := range object.AttributeTypes {
					nested[nestedName] = tftypes.NewValue(nestedType, nil)
				}
				value = nested
			}
		case readFailureAttributes[metadata.TypeName][name] != "":
			value = readFailureAttributes[metadata.TypeName][name]
		case name == "id":
			value = "Things-999999"
		case name == "space_id":
			value = spaceID
		case name == "process_id":
			value = "deploymentprocess-Projects-999999"
		case strings.HasSuffix(name, "_id"):
			value = "Things-999999"
		}
		values[name] = tftypes.NewValue(attributeType, value)
	}

	state := tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, values)}
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: schema.Schema, Raw: state.Raw.Copy()}}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	return metadata.TypeName, resp
}

// A read that fails says nothing about the entity, so every resource has to report it and leave the state alone. This
// covers every resource of the provider, so a new one that drops the error fails here.
func TestEveryResourceReportsAFailedRead(t *testing.T) {
	t.Parallel()
	failures := map[string]struct {
		status      int
		contentType string
		body        string
	}{
		"bad request":                {http.StatusBadRequest, "application/json", `{"ErrorMessage":"injected","Errors":["injected"]}`},
		"unauthorized":               {http.StatusUnauthorized, "application/json", `{"ErrorMessage":"injected"}`},
		"forbidden":                  {http.StatusForbidden, "application/json", `{"ErrorMessage":"injected"}`},
		"server error":               {http.StatusInternalServerError, "application/json", `{"ErrorMessage":"injected"}`},
		"load balancer page":         {http.StatusBadGateway, "text/html", `<html>Bad gateway</html>`},
		"failure without a body":     {http.StatusServiceUnavailable, "text/plain", ``},
		"404 page of a proxy":        {http.StatusNotFound, "text/html", `<html>Not found</html>`},
		"login page instead of JSON": {http.StatusOK, "text/html", `<html>Sign in</html>`},
	}

	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			failing, requests := false, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if failing {
					requests++
					w.Header().Set("Content-Type", failure.contentType)
					w.WriteHeader(failure.status)
					_, _ = w.Write([]byte(failure.body))
					return
				}

				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/feature-toggles") {
					// Without the list, the provider takes every toggle as enabled
					w.WriteHeader(http.StatusNotFound)
				}
				_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],
					"Links":{"Self":"/api","Teams":"/api/teams{/id}","ScopedUserRoles":"/api/scopeduserroles{/id}","Spaces":"/api/spaces{/id}"}}`))
			}))
			defer server.Close()

			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
			require.Empty(t, config.SetOctopus(context.Background()).Errors())
			failing = true

			for _, newResource := range NewOctopusDeployFrameworkProvider().Resources(context.Background()) {
				requests = 0
				typeName, resp := readMissingResource(t, newResource(), config, "Spaces-1")
				if readFailureNoRequest[typeName] {
					continue
				}

				if requests == 0 {
					t.Errorf("%s did not send a request, so the test proves nothing: %v", typeName, resp.Diagnostics.Errors())
				}
				if !resp.Diagnostics.HasError() {
					t.Errorf("%s did not report the failed read", typeName)
				}
				if resp.State.Raw.IsNull() {
					t.Errorf("%s removed the resource from the state", typeName)
				}
			}
		})
	}
}

// The counterpart of the test above, against a real Octopus: an entity that is gone must be removed from the state and
// must not be an error, or a plan could never create it again.
func TestAccEveryResourceRemovesAMissingEntity(t *testing.T) {
	t.Parallel()
	if os.Getenv("OCTOPUS_URL") == "" {
		t.Skip("needs an Octopus instance")
	}
	apiKey := os.Getenv("OCTOPUS_APIKEY")
	if apiKey == "" {
		apiKey = os.Getenv("OCTOPUS_API_KEY")
	}
	config := &Config{Address: os.Getenv("OCTOPUS_URL"), ApiKey: apiKey, SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	// Only the read is of interest, not whether the instance has the feature
	config.FeatureToggles = nil

	for name, spaceID := range map[string]string{"missing entity": "Spaces-1", "missing space": "Spaces-999999"} {
		t.Run(name, func(t *testing.T) {
			for _, newResource := range NewOctopusDeployFrameworkProvider().Resources(context.Background()) {
				typeName, resp := readMissingResource(t, newResource(), config, spaceID)
				if resp.Diagnostics.HasError() {
					t.Errorf("%s reported an error: %v", typeName, resp.Diagnostics.Errors())
				}
				// Settings always exist, so there is nothing to remove
				isSetting := readFailureNoRequest[typeName] || typeName == "octopusdeploy_license" ||
					typeName == "octopusdeploy_built_in_feed" || strings.HasSuffix(typeName, "_configuration") ||
					strings.HasSuffix(typeName, "_policy") || strings.HasSuffix(typeName, "_settings") ||
					strings.HasSuffix(typeName, "_sort_order")
				if !isSetting && !resp.State.Raw.IsNull() {
					t.Errorf("%s left the resource in the state", typeName)
				}
			}
		})
	}
}
