package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

const (
	providerSpace = "Spaces-1"
	resourceSpace = "Spaces-2"
)

// The attributes that hold the space of a resource.
var spaceAttributes = []string{"space_id", "tag_set_space_id"}

// Values that a resource or data source needs before it sends a request, next to its required attributes.
var spaceRequestValues = map[string]map[string]any{
	"octopusdeploy_azure_openid_connect":           {"application_id": "00000000-0000-0000-0000-000000000001", "subscription_id": "00000000-0000-0000-0000-000000000001", "tenant_id": "00000000-0000-0000-0000-000000000001"},
	"octopusdeploy_azure_service_principal":        {"application_id": "00000000-0000-0000-0000-000000000001", "subscription_id": "00000000-0000-0000-0000-000000000001", "tenant_id": "00000000-0000-0000-0000-000000000001"},
	"octopusdeploy_azure_subscription_account":     {"subscription_id": "00000000-0000-0000-0000-000000000001"},
	"octopusdeploy_aws_elastic_container_registry": {"access_key": "key", "secret_key": "secret"},
	// The default, which the made-up state has to repeat: other settings than those of the create are refused
	"octopusdeploy_built_in_feed":    {"is_built_in_repo_sync_enabled": false},
	"octopusdeploy_feature_flag":     {"environments": nil},
	"octopusdeploy_gcs_storage_feed": {"use_service_account_key": true, "service_account_json_key": "key"},
	// Only optional for a project with a project template
	"octopusdeploy_project":       {"lifecycle_id": "Lifecycles-1"},
	"octopusdeploy_script_module": {"script": []any{map[string]any{"body": "echo", "syntax": "Bash"}}},
	"octopusdeploy_step_template": {"parameters": []any{}, "packages": []any{}, "properties": map[string]any{}},
	"octopusdeploy_variable":      {"owner_id": "Projects-1"},
	// The webhook trigger refuses to send a request until it authenticates incoming requests one way or the other.
	"octopusdeploy_webhook_trigger":       {"require_api_key": true},
	"octopusdeploy_step_template(data)":   {"id": "Things-1"},
	"octopusdeploy_tenant_projects(data)": {"tenant_ids": []any{"Tenants-1"}},
}

// Operations that only change the state, or that Octopus has no request for.
var operationsWithoutRequest = map[string]string{
	"octopusdeploy_built_in_feed/delete":                                     "the settings stay",
	"octopusdeploy_community_step_template/update":                           "only a new version sends a request",
	"octopusdeploy_dashboard_configuration/delete":                           "the settings stay when the same run has written them",
	"octopusdeploy_deployment_target_tag/update":                             "every change replaces it",
	"octopusdeploy_environment_sort_order/delete":                            "the order stays",
	"octopusdeploy_kubernetes_monitor/update":                                "the preserve flag is absorbed in place",
	"octopusdeploy_space_default_lifecycle_release_retention_policy/delete":  "the settings stay",
	"octopusdeploy_space_default_lifecycle_tentacle_retention_policy/delete": "the settings stay",
	"octopusdeploy_space_default_runbook_retention_policy/delete":            "the settings stay",
	"octopusdeploy_tag_set_sort_order/delete":                                "the order stays",
	"octopusdeploy_worker_pool_sort_order/delete":                            "the order stays",
}

// Issue #265: the provider is configured for one space and every resource and data source names another one. No request
// may go to the space of the provider, whichever function sent it. TestNoCallIsBoundToTheSpaceOfTheProvider finds the
// calls that ignore the space, and this test the ones that were given the wrong one, or none.
func TestEveryRequestGoesToTheSpaceOfTheResource(t *testing.T) {
	// Some resources take another path when a deprecated attribute is switched back on
	for _, reversals := range []string{"", internal.DeprecationKeyLifecycleRetentionPolicy} {
		t.Run("reversals="+reversals, func(t *testing.T) {
			t.Setenv(internal.DeprecationReversalsEnvVar, reversals)
			newSpaceRequestRun(t).all(t, resourceSpace, func(name string, requests []string, wrong []string, problem string) {
				if len(wrong) > 0 {
					t.Errorf("%s names %s and sent these requests to %s, the space of the provider: %q", name, resourceSpace, providerSpace, wrong)
				}
				_, exempt := operationsWithoutRequest[name]
				if len(requests) == 0 && !exempt {
					t.Errorf("%s did not send a request, so the test proves nothing: %s", name, problem)
				}
				if len(requests) > 0 && exempt {
					t.Errorf("%s sends a request now, remove it from operationsWithoutRequest", name)
				}
			})
		})
	}
}

// The test above can only fail if it recognises a request to the space of the provider. Here every resource names that space.
func TestRequestsToTheSpaceOfTheProviderAreFound(t *testing.T) {
	t.Parallel()
	found := map[string]bool{}
	run := newSpaceRequestRun(t)
	run.all(t, providerSpace, func(name string, _ []string, wrong []string, _ string) {
		typeName, _, _ := strings.Cut(name, "/")
		found[typeName] = found[typeName] || len(wrong) > 0
	})

	missing := []string{}
	for name, ok := range found {
		if !ok {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	// These only use routes without a space
	require.Equal(t, []string{"data.octopusdeploy_gitlab_connections", "data.octopusdeploy_user_roles", "data.octopusdeploy_users",
		"octopusdeploy_scoped_user_role", "octopusdeploy_team"}, missing)
}

type spaceRequestRun struct {
	octopus  *spaceRequestServer
	provider tfprotov6.ProviderServer
	schemas  *tfprotov6.GetProviderSchemaResponse
}

func newSpaceRequestRun(t *testing.T) *spaceRequestRun {
	t.Helper()
	ctx := context.Background()
	run := &spaceRequestRun{octopus: newSpaceRequestServer(t)}
	var err error
	run.provider, err = ProtoV6ProviderFactories()["octopusdeploy"]()
	require.NoError(t, err)
	run.schemas, err = run.provider.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)

	providerType := run.schemas.Provider.ValueType()
	configuration := terraformValue(providerType, map[string]any{"address": run.octopus.URL, "api_key": "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "space_id": providerSpace})
	config, err := tfprotov6.NewDynamicValue(providerType, configuration)
	require.NoError(t, err)
	configured, err := run.provider.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: &config})
	require.NoError(t, err)
	require.Empty(t, configured.Diagnostics)
	return run
}

// all creates, reads, updates and deletes every resource, and reads every data source, that can name a space.
func (run *spaceRequestRun) all(t *testing.T, space string, report func(name string, requests []string, wrong []string, problem string)) {
	t.Helper()
	ctx := context.Background()
	run.octopus.space = space
	call := func(name string, send func() ([]*tfprotov6.Diagnostic, error)) {
		run.octopus.takeRequests()
		diagnostics, err := send()
		require.NoError(t, err, name)
		problem := ""
		for _, diagnostic := range diagnostics {
			problem += diagnostic.Summary + ": " + diagnostic.Detail + "\n"
		}
		requests := run.octopus.takeRequests()
		wrong := slices.DeleteFunc(slices.Clone(requests), func(request string) bool { return !providerSpacePattern.MatchString(request) })
		report(name, requests, wrong, problem)
	}

	tested := 0
	for _, name := range slices.Sorted(maps.Keys(run.schemas.ResourceSchemas)) {
		schema := run.schemas.ResourceSchemas[name]
		if !namesASpace(schema) {
			continue
		}
		tested++
		valueType := schema.ValueType().(tftypes.Object)
		dynamic := func(value tftypes.Value) *tfprotov6.DynamicValue {
			result, err := tfprotov6.NewDynamicValue(valueType, value)
			require.NoError(t, err, name)
			return &result
		}
		null := dynamic(tftypes.NewValue(valueType, nil))
		values := requiredValues(schema.Block, space)
		maps.Copy(values, spaceRequestValues[name])
		config := dynamic(terraformValue(valueType, values))
		proposed := maps.Clone(values)
		for _, attribute := range schema.Block.Attributes {
			if _, configured := values[attribute.Name]; attribute.Computed && !configured {
				proposed[attribute.Name] = tftypes.UnknownValue
			}
		}

		planned, private := dynamic(terraformValue(valueType, proposed)), []byte(nil)
		plan, err := run.provider.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{TypeName: name, PriorState: null, ProposedNewState: planned, Config: config})
		require.NoError(t, err, name)
		if plan.PlannedState != nil {
			planned, private = plan.PlannedState, plan.PlannedPrivate
		}
		call(name+"/create", func() ([]*tfprotov6.Diagnostic, error) {
			resp, err := run.provider.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: null, PlannedState: planned, Config: config, PlannedPrivate: private})
			return resp.Diagnostics, err
		})

		// The answers of the test server are not good enough for every create to finish, so the state is made up
		existing := maps.Clone(values)
		if id, special := spaceRequestIDs[name]; special {
			existing["id"] = id
		} else if _, hasID := valueType.AttributeTypes["id"]; hasID {
			existing["id"] = "Things-1"
		}
		state := dynamic(terraformValue(valueType, existing))
		call(name+"/read", func() ([]*tfprotov6.Diagnostic, error) {
			resp, err := run.provider.ReadResource(ctx, &tfprotov6.ReadResourceRequest{TypeName: name, CurrentState: state})
			return resp.Diagnostics, err
		})
		call(name+"/update", func() ([]*tfprotov6.Diagnostic, error) {
			resp, err := run.provider.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: state, PlannedState: state, Config: config})
			return resp.Diagnostics, err
		})
		call(name+"/delete", func() ([]*tfprotov6.Diagnostic, error) {
			resp, err := run.provider.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{TypeName: name, PriorState: state, PlannedState: null, Config: null})
			return resp.Diagnostics, err
		})
	}
	require.Greater(t, tested, 90)

	for _, name := range slices.Sorted(maps.Keys(run.schemas.DataSourceSchemas)) {
		schema := run.schemas.DataSourceSchemas[name]
		if !namesASpace(schema) {
			continue
		}
		valueType := schema.ValueType()
		values := requiredValues(schema.Block, space)
		maps.Copy(values, spaceRequestValues[name+"(data)"])
		config, err := tfprotov6.NewDynamicValue(valueType, terraformValue(valueType, values))
		require.NoError(t, err, name)
		call("data."+name+"/read", func() ([]*tfprotov6.Diagnostic, error) {
			resp, err := run.provider.ReadDataSource(ctx, &tfprotov6.ReadDataSourceRequest{TypeName: name, Config: &config})
			return resp.Diagnostics, err
		})
	}
}

var spaceRequestIDs = map[string]string{
	"octopusdeploy_tag":            "TagSets-1/Tags-1",
	"octopusdeploy_tenant_project": resourceSpace + ":Tenants-1:Projects-1",
}

var providerSpacePattern = regexp.MustCompile(`(?i)[/=,:]` + providerSpace + `([^0-9]|$)`)

func namesASpace(schema *tfprotov6.Schema) bool {
	return slices.ContainsFunc(schema.Block.Attributes, func(attribute *tfprotov6.SchemaAttribute) bool {
		return slices.Contains(spaceAttributes, attribute.Name) && (attribute.Optional || attribute.Required)
	})
}

// requiredValues makes up a value for everything a configuration has to contain, and names the space.
func requiredValues(block *tfprotov6.SchemaBlock, space string) map[string]any {
	values := map[string]any{}
	for _, attribute := range block.Attributes {
		if slices.Contains(spaceAttributes, attribute.Name) {
			values[attribute.Name] = space
		} else if attribute.Required {
			values[attribute.Name] = exampleValue(attribute.Name, attribute.ValueType())
		}
	}
	for _, nested := range block.BlockTypes {
		if nested.MinItems > 0 {
			values[nested.TypeName] = []any{requiredValues(nested.Block, space)}
		}
	}
	return values
}

func exampleValue(name string, valueType tftypes.Type) any {
	switch typed := valueType.(type) {
	case tftypes.List:
		return []any{exampleValue(strings.TrimSuffix(name, "s"), typed.ElementType)}
	case tftypes.Set:
		return []any{exampleValue(strings.TrimSuffix(name, "s"), typed.ElementType)}
	case tftypes.Map:
		return map[string]any{}
	case tftypes.Object:
		values := map[string]any{}
		for nestedName, nestedType := range typed.AttributeTypes {
			values[nestedName] = exampleValue(nestedName, nestedType)
		}
		return values
	}
	switch {
	case valueType.Is(tftypes.Bool):
		return true
	case valueType.Is(tftypes.Number):
		return 1
	case name == "process_id" || name == "deployment_process_id":
		return "deploymentprocess-Projects-1"
	case name == "strategy":
		return "Forever"
	case name == "installation_id":
		return "4fc5dc0a-6b9a-4c9d-8f39-7d8f0b0b0b0b"
	case strings.HasSuffix(name, "_id"):
		return "Things-1"
	case strings.HasSuffix(name, "uri") || strings.HasSuffix(name, "url"):
		return "https://example.org"
	}
	return "example"
}

// terraformValue converts maps, lists and plain values. What a map leaves out is null, or empty for a block.
func terraformValue(valueType tftypes.Type, value any) tftypes.Value {
	if value == nil || value == tftypes.UnknownValue {
		return tftypes.NewValue(valueType, value)
	}
	elements := func(elementType tftypes.Type) []tftypes.Value {
		converted := []tftypes.Value{}
		for _, element := range value.([]any) {
			converted = append(converted, terraformValue(elementType, element))
		}
		return converted
	}
	switch typed := valueType.(type) {
	case tftypes.Object:
		converted := map[string]tftypes.Value{}
		for name, attributeType := range typed.AttributeTypes {
			converted[name] = terraformValue(attributeType, value.(map[string]any)[name])
		}
		return tftypes.NewValue(valueType, converted)
	case tftypes.Map:
		converted := map[string]tftypes.Value{}
		for name, element := range value.(map[string]any) {
			converted[name] = terraformValue(typed.ElementType, element)
		}
		return tftypes.NewValue(valueType, converted)
	case tftypes.List:
		return tftypes.NewValue(valueType, elements(typed.ElementType))
	case tftypes.Set:
		return tftypes.NewValue(valueType, elements(typed.ElementType))
	}
	return tftypes.NewValue(valueType, value)
}

// spaceRequestServer is an Octopus that has every entity anyone asks for, and remembers the requests.
type spaceRequestServer struct {
	*httptest.Server
	space    string
	mutex    sync.Mutex
	stored   map[string]map[string]any
	requests []string
}

func newSpaceRequestServer(t *testing.T) *spaceRequestServer {
	server := &spaceRequestServer{stored: map[string]map[string]any{}}
	server.Server = httptest.NewServer(server)
	t.Cleanup(server.Close)
	return server
}

func (s *spaceRequestServer) takeRequests() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	requests := s.requests
	s.requests = nil
	return requests
}

func (s *spaceRequestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	w.Header().Set("Content-Type", "application/json")
	answer := func(value any) { _ = json.NewEncoder(w).Encode(value) }

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch path {
	case "/api", "/api/spaces", "/api/spaces/" + providerSpace, "/api/" + providerSpace:
		// What the client reads when the provider starts. It takes the address of a collection from these links, and
		// Octopus writes the space of the client into them.
		links := map[string]string{"Self": path, "Teams": "/api/teams{/id}{?skip,take,ids,spaces}", "Spaces": "/api/spaces{/id}{?skip,take}",
			"ScopedUserRoles": "/api/scopeduserroles{/id}{?skip,take}", "CommunityActionTemplates": "/api/communityactiontemplates{/id}{?skip,take,ids}"}
		for _, collection := range []string{"Accounts", "Channels", "Environments", "Feeds", "Lifecycles", "Machines", "Projects", "ProjectTriggers", "Tenants", "WorkerPools"} {
			links[collection] = "/api/" + providerSpace + "/" + strings.ToLower(collection) + "{/id}{?skip,take,ids,name,partialName}"
		}
		space := map[string]any{"Id": providerSpace, "Name": "Default", "IsDefault": true, "Version": "2099.1.1", "Links": links}
		space["Items"] = []any{maps.Clone(space)}
		answer(space)
		return
	case "/api/configuration/feature-toggles":
		// Without the list, the provider takes every toggle as enabled
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"ErrorMessage":"not found"}`)
		return
	}

	s.requests = append(s.requests, r.Method+" "+r.URL.RequestURI())
	id := path[strings.LastIndex(path, "/")+1:]
	if r.Method == http.MethodPost {
		id = "Things-1"
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.stored[id] = body
	}

	entity := map[string]any{"Name": "example", "Slug": "example", "ProjectId": "Projects-1", "LifecycleId": "Lifecycles-1", "ProjectGroupId": "ProjectGroups-1",
		"VariableSetId": "variableset-1", "WorkerPoolType": "StaticWorkerPool", "DeploymentProcessId": "deploymentprocess-Projects-1", "Version": 1, "Links": map[string]string{
			"Self": path, "Variables": fmt.Sprintf("/api/%s/tenants/%s/variables", s.space, id), "ScopedUserRoles": "/api/teams/" + id + "/scopeduserroles{?skip,take}",
			"DeploymentSettings": fmt.Sprintf("/api/%s/projects/%s/deploymentsettings", s.space, id)}}
	maps.Copy(entity, s.stored[id])
	entity["Id"], entity["SpaceId"] = id, s.space
	if id == "all" {
		answer([]any{entity})
		return
	}
	if _, stored := entity["Items"]; !stored {
		entity["Items"], entity["TotalResults"] = []any{maps.Clone(entity)}, 1
	}
	if r.Method == http.MethodPost {
		w.WriteHeader(http.StatusCreated)
	}
	answer(entity)
}
