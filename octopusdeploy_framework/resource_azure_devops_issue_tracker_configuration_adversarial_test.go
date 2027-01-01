package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const azureDevOpsTestResource = "octopusdeploy_azure_devops_issue_tracker_configuration.test"

func azureDevOpsConfig(connections ...string) string {
	return fmt.Sprintf("resource \"octopusdeploy_azure_devops_issue_tracker_configuration\" \"test\" {\n  is_enabled = true\n  connections = [\n%s\n  ]\n}\n", strings.Join(connections, ",\n"))
}

func checkAzureDevOpsValue(t *testing.T, attribute string, value types.String) validator.StringResponse {
	var validators []validator.String
	for _, field := range configurationSectionByName(t, "azure_devops_issue_tracker_configuration").Field("connections").Fields {
		for _, candidate := range append([]schemas.ConfigurationField{field}, field.Fields...) {
			if candidate.Name == attribute {
				validators = candidate.Validators
			}
		}
	}
	require.NotEmpty(t, validators)
	var response validator.StringResponse
	for _, v := range validators {
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(attribute), ConfigValue: value}, &response)
	}
	// With a path, Terraform prints the line of the configuration, which can hold the token.
	for _, diagnostic := range response.Diagnostics {
		_, hasPath := diagnostic.(interface{ Path() path.Path })
		require.False(t, hasPath, "%v", diagnostic)
	}
	return response
}

// What .NET makes of each URL was measured with System.Uri, which Octopus uses.
func TestAzureDevOpsBaseURLs(t *testing.T) {
	for _, value := range []string{"https://dev.azure.com/example", "https://dev.azure.com/example/", "https://dev.azure.com/example/My Project", "https://dev.azure.com/example/My%20Project",
		"https://example.visualstudio.com", "HTTPS://Tfs.example.com:8443/tfs/DefaultCollection/proj", "https://b\u00fccher.example/x", "https://[::1]:8080/a", "https://10.0.0.1/a", "https://tfs_1/a"} {
		require.Empty(t, checkAzureDevOpsValue(t, "base_url", types.StringValue(value)).Diagnostics, "%q", value)
	}
	for _, value := range []string{"", " ", "not a url", "dev.azure.com/example", "https://", "https:///example", "ftp://dev.azure.com/example", "javascript:alert(1)", " https://dev.azure.com/example",
		"https://dev.azure.com/example\n", "https://dev.azure.com/exa\u200bmple", "https://user:password@dev.azure.com/example", "https://dev.azure.com/example?x=1", "https://dev.azure.com/example?", "https://dev.azure.com/example#x",
		"https://dev.azure.com/example/..", "https://dev.azure.com/example/%2e%2e/other", "https://dev.azure.com//example", "https://dev.azure.com/example//", `https://dev.azure.com\example`, "https://dev.azure.com:99999/example",
		"https://dev.azure.com:/example", "https://a[::1]/example", "https://[::1%25eth0]/a", "https://a..b/example", "https://-a/example", "https://" + strings.Repeat("a", 64) + "/example", "https://dev.azure.com/%zz"} {
		diagnostics := checkAzureDevOpsValue(t, "base_url", types.StringValue(value)).Diagnostics
		require.True(t, diagnostics.HasError(), "%q", value)
		require.NotContains(t, diagnostics[0].Detail(), "password@")
	}
	for _, value := range []string{"http://tfs.example.com/tfs", "https://dev.azure.com", "https://dev.azure.com/", "https://dev.azure.com/a/b/c", "https://dev.azure.com/a/b/_git/c", "https://tfs.example.com/tfs/_build"} {
		diagnostics := checkAzureDevOpsValue(t, "base_url", types.StringValue(value)).Diagnostics
		require.Equal(t, 1, diagnostics.WarningsCount(), "%q", value)
		require.False(t, diagnostics.HasError(), "%q", value)
	}
	require.Empty(t, checkAzureDevOpsValue(t, "base_url", types.StringUnknown()).Diagnostics)
}

func TestAzureDevOpsTokensAndPrefixes(t *testing.T) {
	for _, value := range []string{"", "abc123", "a:b~!"} {
		require.Empty(t, checkAzureDevOpsValue(t, "personal_access_token", types.StringValue(value)).Diagnostics, "%q", value)
	}
	for _, value := range []string{" ", "secret-token\n", " secret-token", "secret-\ttoken", "secret-token\u00e9", "secret-token\u200b", "secret-token\x7f"} {
		diagnostics := checkAzureDevOpsValue(t, "personal_access_token", types.StringValue(value)).Diagnostics
		require.True(t, diagnostics.HasError(), "%q", value)
		require.NotContains(t, diagnostics[0].Detail(), "secret-token")
	}
	for value, warnings := range map[string]int{"": 0, "Release note:": 0, "Release note: ": 0, " Release note:": 1, " ": 1, "\nx": 1} {
		require.Equal(t, warnings, checkAzureDevOpsValue(t, "release_note_prefix", types.StringValue(value)).Diagnostics.WarningsCount(), "%q", value)
	}
}

func TestAzureDevOpsURLSpellings(t *testing.T) {
	keyField, found := configurationKeyField(configurationSectionByName(t, "azure_devops_issue_tracker_configuration").Field("connections").Fields)
	require.True(t, found)
	for a, b := range map[string]string{
		"https://dev.azure.com/example":    "https://dev.azure.com/example/",
		"HTTPS://DEV.azure.com/example":    "https://dev.azure.com:443/example/",
		"http://tfs/a":                     "http://tfs:80/a",
		"https://dev.azure.com/a/My%20App": "https://dev.azure.com/a/My App/",
		"not a url":                        "not a url/",
	} {
		require.True(t, keyField.SameKey(a, b), "%q %q", a, b)
	}
	for a, b := range map[string]string{
		"https://dev.azure.com/example": "https://dev.azure.com/Example",
		"https://dev.azure.com/a":       "http://dev.azure.com/a",
		"https://tfs/a":                 "https://tfs:8443/a",
		"https://dev.azure.com/a/b":     "https://dev.azure.com/a%2Fb",
		"https://dev.azure.com/a?x":     "https://dev.azure.com/a",
	} {
		require.False(t, keyField.SameKey(a, b), "%q %q", a, b)
	}
}

// The test framework cannot assert a warning.
func TestAzureDevOpsWarnsAboutConnectionsThatDisappear(t *testing.T) {
	const a, b = "https://dev.azure.com/a", "https://dev.azure.com/b"
	section := configurationSectionByName(t, "azure_devops_issue_tracker_configuration")
	schema := section.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	listType := objectType.AttributeTypes["connections"].(tftypes.List)
	itemType := listType.ElementType.(tftypes.Object)

	object := func(enabled any, connections ...[2]any) tftypes.Value {
		items := []tftypes.Value{}
		for _, connection := range connections {
			items = append(items, tftypes.NewValue(itemType, map[string]tftypes.Value{
				"base_url":              tftypes.NewValue(tftypes.String, connection[0]),
				"personal_access_token": tftypes.NewValue(tftypes.String, connection[1]),
				"release_note_options":  tftypes.NewValue(itemType.AttributeTypes["release_note_options"], nil),
			}))
		}
		return tftypes.NewValue(objectType, map[string]tftypes.Value{
			"id": tftypes.NewValue(tftypes.String, section.ID), "is_enabled": tftypes.NewValue(tftypes.Bool, enabled), "connections": tftypes.NewValue(listType, items),
		})
	}
	none := tftypes.NewValue(objectType, nil)

	for name, test := range map[string]struct {
		config, state tftypes.Value
		held          map[string]bool
		warning       string
	}{
		"create over another one":       {config: object(true, [2]any{a, "t"}), state: none, held: map[string]bool{b: false}, warning: "connections in Octopus will be removed"},
		"create over the same one":      {config: object(true, [2]any{a, nil}), state: none, held: map[string]bool{a + "/": true}},
		"create, not known yet":         {config: object(true, [2]any{tftypes.UnknownValue, nil}), state: none, held: map[string]bool{b: true}},
		"renamed without a token":       {config: object(true, [2]any{b, nil}), state: object(true, [2]any{a, nil}), held: map[string]bool{a: true}, warning: "personal_access_token is not kept"},
		"renamed with a token":          {config: object(true, [2]any{b, "t"}), state: object(true, [2]any{a, nil}), held: map[string]bool{a: true}},
		"renamed, no token to lose":     {config: object(true, [2]any{b, nil}), state: object(true, [2]any{a, nil}), held: map[string]bool{a: false}},
		"removed, which the plan shows": {config: object(true, [2]any{b, nil}), state: object(true, [2]any{a, nil}, [2]any{b, nil}), held: map[string]bool{a: true, b: true}},
		"switched off":                  {config: object(false, [2]any{a, nil}), state: object(false, [2]any{a, nil}), warning: "connections has no effect"},
		"switched off and empty":        {config: object(false), state: object(false)},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if !strings.HasSuffix(r.URL.Path, "/configuration/issuetracker-azuredevops-v2/values") {
					_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.1","Id":"Spaces-1","Items":[],"Links":{}}`))
					return
				}
				connections := []any{}
				for key, hasToken := range test.held {
					connections = append(connections, map[string]any{"Id": key, "BaseUrl": key, "PersonalAccessToken": map[string]any{"HasValue": hasToken}})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"IsEnabled": true, "Connections": connections})
			}))
			t.Cleanup(server.Close)
			address, err := url.Parse(server.URL)
			require.NoError(t, err)
			octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
			require.NoError(t, err)

			request := frameworkResource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: test.config},
				Plan:   tfsdk.Plan{Schema: schema, Raw: test.config},
				State:  tfsdk.State{Schema: schema, Raw: test.state},
			}
			response := frameworkResource.ModifyPlanResponse{Plan: request.Plan}
			(&configurationSectionResource{Config: &Config{Client: octopus}, section: section}).ModifyPlan(context.Background(), request, &response)

			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			if test.warning == "" {
				require.Empty(t, response.Diagnostics)
				return
			}
			require.Len(t, response.Diagnostics, 1)
			require.Equal(t, test.warning, response.Diagnostics[0].Summary())
		})
	}
}

func TestAccAzureDevOpsIssueTrackerConfigurationAdversarial(t *testing.T) {
	parallelExclusive(t, "azure_devops_issue_tracker_configuration")
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "azure_devops_issue_tracker_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })

	// set replaces the connections in Octopus. An Id keeps the stored token, as hasToken says.
	set := func(connections ...map[string]any) {
		require.NoError(t, writeConfigurationSection(octoClient, section, map[string]any{"IsEnabled": true, "Connections": connections}))
	}
	connection := func(id any, baseURL string, hasToken bool, newToken any, prefix any) map[string]any {
		return map[string]any{"Id": id, "BaseUrl": baseURL, "PersonalAccessToken": map[string]any{"HasValue": hasToken, "NewValue": newToken}, "ReleaseNoteOptions": map[string]any{"ReleaseNotePrefix": prefix}}
	}
	held := func(jsonPath string) string {
		server, err := readConfigurationSection(octoClient, section)
		require.NoError(t, err)
		value, _ := configurationJSONPath(server, jsonPath)
		return configurationJSONText(value)
	}
	// Octopus adds a slash to every base URL in its cache when it reads the work items of a build.
	readWorkItems := func() {
		set(connection(held("Connections.0.Id"), "https://dev.azure.com/example/", true, nil, held("Connections.0.ReleaseNoteOptions.ReleaseNotePrefix")))
	}
	action := func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(azureDevOpsTestResource, action)}}
	}
	refused := func(message string, connections ...string) resource.TestStep {
		return resource.TestStep{Config: azureDevOpsConfig(connections...), PlanOnly: true, ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`))}
	}

	const omitted = `{ base_url = "https://dev.azure.com/example" }`
	var id string
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: []resource.TestStep{
		refused("Invalid Azure DevOps URL", `{ base_url = "not a url" }`),
		refused("Invalid personal access token", `{
base_url = "https://dev.azure.com/example"
personal_access_token = "token\n"
}`),
		refused("must name a unique base_url", omitted, `{ base_url = "https://dev.azure.com/example/" }`),
		{
			// The configuration does not name the token, which Octopus already holds.
			PreConfig: func() { set(connection(nil, "https://dev.azure.com/example", true, "stored", "First:")) },
			Config:    azureDevOpsConfig(omitted),
			Check: func(*terraform.State) error {
				id = held("Connections.0.Id")
				return testConfigurationSectionAPI(section, map[string]string{"Connections.0.PersonalAccessToken.HasValue": "true"})(nil)
			},
		},
		{PreConfig: readWorkItems, Config: azureDevOpsConfig(omitted), ConfigPlanChecks: action(plancheck.ResourceActionNoop)},
		{
			// A change after such a lookup used to make a new connection, without the token.
			PreConfig: readWorkItems,
			Config: azureDevOpsConfig(`{
base_url = "https://dev.azure.com/example"
release_note_options = { release_note_prefix = "Second:" }
}`),
			Check: func(state *terraform.State) error {
				return resource.ComposeAggregateTestCheckFunc(
					testConfigurationSectionAPI(section, map[string]string{"Connections.0.Id": id, "Connections.0.PersonalAccessToken.HasValue": "true", "Connections.0.ReleaseNoteOptions.ReleaseNotePrefix": "Second:"}),
					resource.TestCheckResourceAttr(azureDevOpsTestResource, "connections.0.base_url", "https://dev.azure.com/example"),
				)(state)
			},
		},
		{
			// A new connection in front does not take over what the first one holds.
			Config: azureDevOpsConfig(`{
base_url = "https://dev.azure.com/other"
personal_access_token = "other"
}`, omitted),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(azureDevOpsTestResource, "connections.0.release_note_options.release_note_prefix"),
				resource.TestCheckResourceAttr(azureDevOpsTestResource, "connections.1.release_note_options.release_note_prefix", "Second:"),
				testConfigurationSectionAPI(section, map[string]string{"Connections.0.ReleaseNoteOptions.ReleaseNotePrefix": "", "Connections.1.PersonalAccessToken.HasValue": "true"}),
			),
		},
		{
			// Somebody removes the token.
			PreConfig: func() {
				set(connection(nil, "https://dev.azure.com/other", false, nil, nil), connection(id, "https://dev.azure.com/example", true, nil, "Second:"))
			},
			Config: azureDevOpsConfig(`{
base_url = "https://dev.azure.com/other"
personal_access_token = "other"
}`, omitted),
			ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
			Check:            testConfigurationSectionAPI(section, map[string]string{"Connections.0.PersonalAccessToken.HasValue": "true", "Connections.1.PersonalAccessToken.HasValue": "true"}),
		},
		{
			Config: azureDevOpsConfig(`{
base_url = "https://dev.azure.com/other"
personal_access_token = ""
}`),
			Check: testConfigurationSectionAPI(section, map[string]string{"Connections.0.PersonalAccessToken.HasValue": "false"}),
		},
		{
			// Somebody adds a token where the configuration wants none.
			PreConfig: func() { set(connection(nil, "https://dev.azure.com/other", true, "added", nil)) },
			Config: azureDevOpsConfig(`{
base_url = "https://dev.azure.com/other"
personal_access_token = ""
}`),
			ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
			Check:            testConfigurationSectionAPI(section, map[string]string{"Connections.0.PersonalAccessToken.HasValue": "false"}),
		},
	}})
}
