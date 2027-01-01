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
	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

const gitHubIssueTrackerTestResource = "octopusdeploy_github_issue_tracker_configuration.test"

func gitHubIssueTrackerConfig(body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_github_issue_tracker_configuration\" \"test\" {\n%s\n}\n", body)
}

// The test framework cannot assert a warning, so the plan is driven directly against a fake Octopus.
func TestGitHubIssueTrackerWarnsAboutSwitchedOffSettings(t *testing.T) {
	section := configurationSectionByName(t, "github_issue_tracker_configuration")
	schema := section.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	optionsType := objectType.AttributeTypes["release_note_options"].(tftypes.Object)

	object := func(enabled, baseURL, prefix any) tftypes.Value {
		return tftypes.NewValue(objectType, map[string]tftypes.Value{
			"id":       tftypes.NewValue(tftypes.String, section.ID),
			"base_url": tftypes.NewValue(tftypes.String, baseURL),
			"release_note_options": tftypes.NewValue(optionsType, map[string]tftypes.Value{
				"username":            tftypes.NewValue(tftypes.String, nil),
				"password":            tftypes.NewValue(tftypes.String, nil),
				"release_note_prefix": tftypes.NewValue(tftypes.String, prefix),
			}),
			"is_enabled": tftypes.NewValue(tftypes.Bool, enabled),
		})
	}
	none := tftypes.NewValue(objectType, nil)

	for name, test := range map[string]struct {
		config   tftypes.Value
		held     bool // what the fake Octopus reports for is_enabled
		warnings []string
	}{
		"settings while the switch is off": {
			config:   object(false, "https://github.com", nil),
			held:     true,
			warnings: []string{"base_url has no effect"},
		},
		"object setting while the switch is off": {
			config:   object(false, nil, "Release note:"),
			held:     true,
			warnings: []string{"release_note_options has no effect"},
		},
		"both settings while the switch is off": {
			config:   object(false, "https://github.com", "Release note:"),
			held:     true,
			warnings: []string{"base_url has no effect", "release_note_options has no effect"},
		},
		"switch left out and off in Octopus": {
			config:   object(nil, "https://github.com", nil),
			held:     false,
			warnings: []string{"base_url has no effect"},
		},
		"switch left out and on in Octopus": {
			config: object(nil, "https://github.com", nil),
			held:   true,
		},
		"switch on": {
			config: object(true, "https://github.com", "Release note:"),
			held:   false,
		},
		"nothing named": {
			config: object(nil, nil, nil),
			held:   false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if !strings.HasSuffix(r.URL.Path, "/configuration/issuetracker-github/values") {
					_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.1","Id":"Spaces-1","Items":[],"Links":{}}`))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"BaseUrl": "https://held.example.com", "IsEnabled": test.held,
					"ReleaseNoteOptions": map[string]any{"Username": "", "Password": map[string]any{"HasValue": false}, "ReleaseNotePrefix": ""},
				})
			}))
			t.Cleanup(server.Close)
			address, err := url.Parse(server.URL)
			require.NoError(t, err)
			octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
			require.NoError(t, err)

			request := frameworkResource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: test.config},
				Plan:   tfsdk.Plan{Schema: schema, Raw: test.config},
				State:  tfsdk.State{Schema: schema, Raw: none},
			}
			response := frameworkResource.ModifyPlanResponse{Plan: request.Plan}
			(&configurationSectionResource{Config: &Config{Client: octopus}, section: section}).ModifyPlan(context.Background(), request, &response)

			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			var summaries []string
			for _, diagnostic := range response.Diagnostics {
				summaries = append(summaries, diagnostic.Summary())
			}
			require.ElementsMatch(t, test.warnings, summaries)
		})
	}
}

func TestAccGitHubIssueTrackerConfigurationAdversarial(t *testing.T) {
	parallelExclusive(t, "github_issue_tracker_configuration")
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "github_issue_tracker_configuration")
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writeConfigurationSection(octoClient, section, before)) })

	refused := func(message, body string) resource.TestStep {
		return resource.TestStep{
			Config:      gitHubIssueTrackerConfig(body),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(message), " ", `\s+`)),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Octopus stores any text as the base URL and builds every work item link from it, so a
			// value that is not a URL makes the links broken and one with credentials shows them.
			refused("Invalid GitHub issue tracker URL", `base_url = "not a url"`),
			refused("Invalid GitHub issue tracker URL", `base_url = " https://github.com"`),
			refused("Invalid GitHub issue tracker URL", `base_url = "https://user:s3cr3t-token@github.com"`),
			refused("Invalid GitHub issue tracker URL", `base_url = "https://github.com?x=1"`),
			refused("Invalid GitHub issue tracker URL", `base_url = "https://github.com/a/../b"`),
			// Octopus stores a release note prefix it cannot compile, and every release note then
			// falls back to the number of the issue with nothing an author can act on.
			refused("Invalid release note prefix", `base_url = "https://github.example.com"
release_note_options = { release_note_prefix = "Release note [" }`),
			refused("Invalid release note prefix", `base_url = "https://github.example.com"
release_note_options = { release_note_prefix = "a{2,1}" }`),
			refused("Invalid release note prefix", `base_url = "https://github.example.com"
release_note_options = { release_note_prefix = "(?i)*Release" }`),
			{
				// An escaped prefix compiles, so it applies and is stored exactly as written.
				Config: gitHubIssueTrackerConfig(`
  is_enabled = true
  base_url   = "https://github.example.com"
  release_note_options = {
    password            = "personal-access-token"
    release_note_prefix = "Release note \\(v2\\):"
  }`),
				Check: testConfigurationSectionAPI(section, map[string]string{
					"BaseUrl":                              "https://github.example.com",
					"ReleaseNoteOptions.Password.HasValue": "true",
					"ReleaseNoteOptions.ReleaseNotePrefix": `Release note \(v2\):`,
				}),
			},
			{
				// The configuration leaves the password out, which Octopus already holds.
				Config: gitHubIssueTrackerConfig(`
  is_enabled = true
  base_url   = "https://github.example.com"
  release_note_options = {
    release_note_prefix = "Release note:"
  }`),
				Check: testConfigurationSectionAPI(section, map[string]string{
					"ReleaseNoteOptions.Password.HasValue": "true",
					"ReleaseNoteOptions.ReleaseNotePrefix": "Release note:",
				}),
			},
			{
				ResourceName:            gitHubIssueTrackerTestResource,
				ImportState:             true,
				ImportStateId:           section.ID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"release_note_options.password"},
			},
			{
				Config: gitHubIssueTrackerConfig(`
  is_enabled = true
  base_url   = "https://github.example.com"
  release_note_options = {
    password            = ""
    release_note_prefix = ""
  }`),
				Check: testConfigurationSectionAPI(section, map[string]string{
					"ReleaseNoteOptions.Password.HasValue": "false",
					"ReleaseNoteOptions.ReleaseNotePrefix": "",
				}),
			},
		},
	})
}
