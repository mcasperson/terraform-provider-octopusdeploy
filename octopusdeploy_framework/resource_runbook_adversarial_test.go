package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/runbooks"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

const runbookAdversarialRunbook = `{
  "Id": "Runbooks-1",
  "Name": "Old name",
  "Description": "old",
  "ProjectId": "Projects-1",
  "SpaceId": "Spaces-1",
  "RunbookProcessId": "RunbookProcess-1",
  "PublishedRunbookSnapshotId": "RunbookSnapshots-1",
  "MultiTenancyMode": "Tenanted",
  "EnvironmentScope": "Specified",
  "Environments": ["Environments-2"],
  "DefaultGuidedFailureMode": "On",
  "ForcePackageDownload": true,
  "RunbookTags": ["keep"],
  "ConnectivityPolicy": {"AllowDeploymentsToNoTargets": true, "ExcludeUnhealthyTargets": true, "SkipMachineBehavior": "SkipUnavailableMachines", "TargetRoles": ["role1"]},
  "RunRetentionPolicy": {"Strategy": "Count", "QuantityToKeep": 5, "Unit": "Days", "ShouldKeepForever": false}
}`

func runbookAdversarialServer(t *testing.T, capture *[]byte, deleteStatus int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/Spaces-1/projects/Projects-1":
			_, _ = w.Write([]byte(`{"Id":"Projects-1","Name":"P","LifecycleId":"Lifecycles-1","ProjectGroupId":"ProjectGroups-1"}`))
		case "GET /api/Spaces-1/runbooks/Runbooks-1":
			_, _ = w.Write([]byte(runbookAdversarialRunbook))
		case "POST /api/Spaces-1/runbooks":
			body, _ := io.ReadAll(r.Body)
			*capture = body
			_, _ = w.Write([]byte(runbookAdversarialRunbook))
		case "PUT /api/Spaces-1/runbooks/Runbooks-1":
			body, _ := io.ReadAll(r.Body)
			*capture = body
			_, _ = w.Write([]byte(runbookAdversarialRunbook))
		case "DELETE /api/Spaces-1/runbooks/Runbooks-1":
			w.WriteHeader(deleteStatus)
			_, _ = w.Write([]byte(`{"ErrorMessage":"Resource is not found"}`))
		default:
			_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default"}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func runbookAdversarialResource(t *testing.T, server *httptest.Server) (*runbookTypeResource, resource.SchemaResponse) {
	t.Helper()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	r := &runbookTypeResource{Config: config}
	var schema resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schema)
	return r, schema
}

func runbookAdversarialValue(schema resource.SchemaResponse, overrides map[string]tftypes.Value) tftypes.Value {
	objectType := schema.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range overrides {
		values[name] = value
	}
	return tftypes.NewValue(objectType, values)
}

// An update whose plan does not know the computed values must not reset them
// to the NewRunbook defaults (Untenanted / All / EnvironmentDefault / false).
func TestRunbookUpdatePreservesUnknownComputedValues(t *testing.T) {
	var sent []byte
	server := runbookAdversarialServer(t, &sent, http.StatusNoContent)
	r, schema := runbookAdversarialResource(t, server)

	unknownString := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	unknownList := func() tftypes.Value {
		return tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, tftypes.UnknownValue)
	}
	plan := tfsdk.Plan{Schema: schema.Schema, Raw: runbookAdversarialValue(schema, map[string]tftypes.Value{
		"id":                            tftypes.NewValue(tftypes.String, "Runbooks-1"),
		"space_id":                      tftypes.NewValue(tftypes.String, "Spaces-1"),
		"project_id":                    tftypes.NewValue(tftypes.String, "Projects-1"),
		"name":                          tftypes.NewValue(tftypes.String, "New name"),
		"description":                   tftypes.NewValue(tftypes.String, "new"),
		"multi_tenancy_mode":            unknownString,
		"environment_scope":             unknownString,
		"environments":                  unknownList(),
		"default_guided_failure_mode":   unknownString,
		"force_package_download":        tftypes.NewValue(tftypes.Bool, tftypes.UnknownValue),
		"runbook_process_id":            unknownString,
		"published_runbook_snapshot_id": unknownString,
		"runbook_tags":                  tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, tftypes.UnknownValue),
	})}
	state := tfsdk.State{Schema: schema.Schema, Raw: runbookAdversarialValue(schema, map[string]tftypes.Value{
		"id":         tftypes.NewValue(tftypes.String, "Runbooks-1"),
		"space_id":   tftypes.NewValue(tftypes.String, "Spaces-1"),
		"project_id": tftypes.NewValue(tftypes.String, "Projects-1"),
	})}

	updated := resource.UpdateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(context.Background()), nil)}}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updated)
	require.False(t, updated.Diagnostics.HasError(), "%v", updated.Diagnostics)

	var body map[string]any
	require.NoError(t, json.Unmarshal(sent, &body))
	require.Equal(t, "New name", body["Name"])
	require.Equal(t, "Tenanted", body["MultiTenancyMode"])
	require.Equal(t, "Specified", body["EnvironmentScope"])
	require.Equal(t, []any{"Environments-2"}, body["Environments"])
	require.Equal(t, "On", body["DefaultGuidedFailureMode"])
	require.Equal(t, true, body["ForcePackageDownload"])
	require.Equal(t, []any{"keep"}, body["RunbookTags"])
}

// A create with unknown computed values must send the defaults, not empty strings.
func TestRunbookCreateWithUnknownComputedValuesSendsDefaults(t *testing.T) {
	var sent []byte
	server := runbookAdversarialServer(t, &sent, http.StatusNoContent)
	r, schema := runbookAdversarialResource(t, server)

	unknownString := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	plan := tfsdk.Plan{Schema: schema.Schema, Raw: runbookAdversarialValue(schema, map[string]tftypes.Value{
		"space_id":                      tftypes.NewValue(tftypes.String, "Spaces-1"),
		"project_id":                    tftypes.NewValue(tftypes.String, "Projects-1"),
		"name":                          tftypes.NewValue(tftypes.String, "New"),
		"description":                   tftypes.NewValue(tftypes.String, ""),
		"multi_tenancy_mode":            unknownString,
		"environment_scope":             unknownString,
		"default_guided_failure_mode":   unknownString,
		"force_package_download":        tftypes.NewValue(tftypes.Bool, tftypes.UnknownValue),
		"runbook_process_id":            unknownString,
		"published_runbook_snapshot_id": unknownString,
		"environments":                  tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, tftypes.UnknownValue),
		"runbook_tags":                  tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, tftypes.UnknownValue),
		"connectivity_policy":           tftypes.NewValue(schema.Schema.Type().TerraformType(context.Background()).(tftypes.Object).AttributeTypes["connectivity_policy"], tftypes.UnknownValue),
	})}

	created := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(context.Background()), nil)}}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &created)
	require.False(t, created.Diagnostics.HasError(), "%v", created.Diagnostics)

	var body map[string]any
	require.NoError(t, json.Unmarshal(sent, &body))
	require.Equal(t, "All", body["EnvironmentScope"])
	require.Equal(t, "EnvironmentDefault", body["DefaultGuidedFailureMode"])
	require.Equal(t, "Untenanted", body["MultiTenancyMode"])
}

// Deleting a runbook that is already gone is a successful delete.
func TestRunbookDeleteOfMissingRunbookIsSuccess(t *testing.T) {
	var sent []byte
	server := runbookAdversarialServer(t, &sent, http.StatusNotFound)
	r, schema := runbookAdversarialResource(t, server)
	state := tfsdk.State{Schema: schema.Schema, Raw: runbookAdversarialValue(schema, map[string]tftypes.Value{
		"id":         tftypes.NewValue(tftypes.String, "Runbooks-1"),
		"space_id":   tftypes.NewValue(tftypes.String, "Spaces-1"),
		"project_id": tftypes.NewValue(tftypes.String, "Projects-1"),
	})}
	removed := resource.DeleteResponse{State: tfsdk.State{Schema: schema.Schema, Raw: state.Raw.Copy()}}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &removed)
	require.False(t, removed.Diagnostics.HasError(), "%v", removed.Diagnostics)
}

// Refresh must read retention_policy_with_strategy back from the API, not
// leave the planned values untouched.
func TestRunbookRefreshReadsStrategyRetentionPolicy(t *testing.T) {
	planned := types.ListValueMust(
		types.ObjectType{AttrTypes: schemas.GetRunbookRetentionPolicyObjectType()},
		[]attr.Value{types.ObjectValueMust(schemas.GetRunbookRetentionPolicyObjectType(), map[string]attr.Value{
			"strategy":         types.StringValue("Count"),
			"quantity_to_keep": types.Int64Value(99),
			"unit":             types.StringValue("Items"),
		})},
	)
	model := schemas.RunbookTypeResourceModel{RunRetentionPolicyWithStrategy: planned}
	api := &runbooks.Runbook{
		Name:               "RB",
		ProjectID:          "Projects-1",
		SpaceID:            "Spaces-1",
		RunRetentionPolicy: runbooks.NewDefaultRunbookRetentionPolicy(),
	}
	diags := model.RefreshFromApiResponse(context.Background(), api)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, 1, len(model.RunRetentionPolicyWithStrategy.Elements()))
	elem := model.RunRetentionPolicyWithStrategy.Elements()[0].(types.Object)
	require.Equal(t, "Default", elem.Attributes()["strategy"].(types.String).ValueString())
	require.True(t, elem.Attributes()["quantity_to_keep"].(types.Int64).IsNull())
	require.True(t, elem.Attributes()["unit"].(types.String).IsNull())
}
