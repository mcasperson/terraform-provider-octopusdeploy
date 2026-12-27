package octopusdeploy_framework

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// Deleting an environment, project or tenant removes it from the deployment freezes that refer to it. Terraform deletes them
// in parallel, and Octopus refuses all but one of the deletes that change the same freeze. It also refuses to delete an Argo
// CD gateway while its health check stores a result.
func TestDeleteIsRepeatedWhenTheDataChangedAtTheSameTime(t *testing.T) {
	const outOfDate = "Modification failed for 'DeploymentFreeze' document with 'DeploymentFreezes-1' Id because submitted data was out of date. Refresh the document and try again."
	const rowOutOfDate = "The database operation was expected to affect 1 row(s), but actually affected 0 row(s); data may have been modified or deleted since entities were loaded. See https://go.microsoft.com/fwlink/?LinkId=527962 for information on understanding and handling optimistic concurrency exceptions."
	for name, create := range map[string]func(*Config) resource.Resource{
		"argocdgateways": func(c *Config) resource.Resource { return &argoCDGatewayResource{Config: c} },
		"environments":   func(c *Config) resource.Resource { return &environmentTypeResource{Config: c} },
		"projects":       func(c *Config) resource.Resource { return &projectResource{Config: c} },
		"tenants":        func(c *Config) resource.Resource { return &tenantTypeResource{Config: c} },
	} {
		for _, test := range []struct {
			name, refusal string
			refusals      int
			deletes       int
			fails         bool
		}{
			{"out of date", outOfDate, 1, 2, false},
			{"row out of date", rowOutOfDate, 1, 2, false},
			{"always out of date", outOfDate, 100, errors.TransientFailureRetries + 1, true},
			{"another error", "It is in use.", 100, 1, true},
		} {
			t.Run(name+" "+test.name, func(t *testing.T) {
				t.Parallel()
				deletes := 0
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.Method != http.MethodDelete {
						_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
						return
					}
					if !strings.HasSuffix(r.URL.Path, "/"+name+"/Entity-1") {
						t.Errorf("unexpected delete of %s", r.URL.Path)
					}
					deletes++
					if deletes <= test.refusals {
						w.WriteHeader(http.StatusBadRequest)
						_, _ = w.Write([]byte(`{"ErrorMessage":"There was a problem with your request.","Errors":["` + test.refusal + `"]}`))
					}
				}))
				t.Cleanup(server.Close)
				config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
				require.Empty(t, config.SetOctopus(t.Context()).Errors())

				deleted := create(config)
				var schema resource.SchemaResponse
				deleted.Schema(t.Context(), resource.SchemaRequest{}, &schema)
				objectType := schema.Schema.Type().TerraformType(t.Context()).(tftypes.Object)
				values := map[string]tftypes.Value{}
				for attribute, attributeType := range objectType.AttributeTypes {
					values[attribute] = tftypes.NewValue(attributeType, nil)
				}
				values["id"] = tftypes.NewValue(tftypes.String, "Entity-1")
				values["space_id"] = tftypes.NewValue(tftypes.String, "Spaces-1")
				state := tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, values)}

				response := resource.DeleteResponse{State: state}
				deleted.Delete(t.Context(), resource.DeleteRequest{State: state}, &response)
				require.Equal(t, test.fails, response.Diagnostics.HasError(), "%v", response.Diagnostics)
				require.Equal(t, test.deletes, deletes)
			})
		}
	}
}
