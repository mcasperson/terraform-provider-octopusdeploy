package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// These tests cover https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/277:
// configured values that never reached Octopus, and values in Octopus that an update removed.

func droppedFieldsTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// checkOctopusHolds compares one property of the document at collection/<id of the resource>.
func checkOctopusHolds(t *testing.T, address, collection string, want map[string]any) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		document := octopusDocument(t, collection+"/"+state.RootModule().Resources[address].Primary.ID, nil)
		for property, value := range want {
			if fmt.Sprint(document[property]) != fmt.Sprint(value) {
				return fmt.Errorf("Octopus holds %s = %v for %s, want %v", property, document[property], address, value)
			}
		}
		return nil
	}
}

func expectAction(address string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, action)}}
}

func TestAccEnvironmentSendsTheConfiguredSlug(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	slug := strings.ToLower(name)
	address := "octopusdeploy_environment.test"
	config := func(extra string) string {
		return fmt.Sprintf("resource \"octopusdeploy_environment\" \"test\" {\n  name = %q\n  %s\n}\n", name, extra)
	}
	holds := func(slug string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(address, "slug", slug),
			checkOctopusHolds(t, address, "environments", map[string]any{"Slug": slug}),
		)
	}

	droppedFieldsTest(t,
		resource.TestStep{Config: config(fmt.Sprintf("slug = %q", slug+"-one")), Check: holds(slug + "-one")},
		resource.TestStep{Config: config(fmt.Sprintf("slug = %q", slug+"-two")), Check: holds(slug + "-two")},
		resource.TestStep{Config: config(`description = "the slug stays"`), Check: holds(slug + "-two")},
		resource.TestStep{Config: config(`slug = ""`), ExpectError: regexp.MustCompile("lowercase letters")},
		resource.TestStep{Config: config(`slug = "Not A Slug"`), ExpectError: regexp.MustCompile("lowercase letters")},
		resource.TestStep{Config: config(`description = "the slug stays"`), ConfigPlanChecks: expectAction(address, plancheck.ResourceActionNoop)},
	)
}

// An attribute the configuration leaves out is unknown in an update plan. It was sent as
// nothing, which removed what Octopus held.
func TestAccUpdateKeepsWhatTheConfigurationLeavesOut(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	slug := strings.ToLower(name)
	config := func(text string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_tag_set" "tags" {
  name   = "%[1]s tags"
  scopes = ["Environment", "Project", "Runbook"]
}
resource "octopusdeploy_tag" "tag" {
  name       = "one"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.tags.id
}
resource "octopusdeploy_environment" "test" {
  name        = "%[1]s"
  description = "%[2]s"
  depends_on  = [octopusdeploy_tag.tag]
}
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  take         = 1
}
resource "octopusdeploy_project_group" "test" {
  name        = "%[1]s"
  description = "%[2]s"
}
resource "octopusdeploy_project" "test" {
  name             = "%[1]s"
  description      = "%[2]s"
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.test.id
  depends_on       = [octopusdeploy_tag.tag]
}
resource "octopusdeploy_runbook" "test" {
  name        = "%[1]s"
  description = "%[2]s"
  project_id  = octopusdeploy_project.test.id
}
resource "octopusdeploy_tag_set" "test" {
  name = "%[1]s %[2]s"
}
resource "octopusdeploy_username_password_account" "test" {
  name     = "%[1]s %[2]s"
  username = "user"
  password = "password"
  depends_on = [octopusdeploy_environment.test] # for the order of the destroy
}
resource "octopusdeploy_azure_subscription_account" "test" {
  name            = "%[1]s %[2]s az"
  subscription_id = "11111111-1111-1111-1111-111111111111"
  depends_on = [octopusdeploy_environment.test] # for the order of the destroy
}
resource "octopusdeploy_generic_oidc_account" "test" {
  name = "%[1]s %[2]s oidc"
  depends_on = [octopusdeploy_environment.test] # for the order of the destroy
}
`, name, text)
	}

	tag := []any{name + " tags/one"}
	values := []struct {
		address, collection string
		held                map[string]any
	}{
		{"octopusdeploy_environment.test", "environments", map[string]any{"EnvironmentTags": tag, "SortOrder": 41}},
		{"octopusdeploy_project_group.test", "projectgroups", map[string]any{"Slug": slug + "-group"}},
		{"octopusdeploy_project.test", "projects", map[string]any{"ProjectTags": tag}},
		{"octopusdeploy_runbook.test", "runbooks", map[string]any{"RunbookTags": tag}},
		{"octopusdeploy_tag_set.test", "tagsets", map[string]any{"Description": "held", "SortOrder": 42, "Scopes": []any{"Runbook", "Tenant"}, "Type": "SingleSelect"}},
		{"octopusdeploy_username_password_account.test", "accounts", nil},
		{"octopusdeploy_azure_subscription_account.test", "accounts", nil},
		{"octopusdeploy_generic_oidc_account.test", "accounts", nil},
	}
	paths := make([]string, len(values))

	droppedFieldsTest(t,
		resource.TestStep{
			Config: config("before"),
			Check: func(state *terraform.State) error {
				environment := state.RootModule().Resources["octopusdeploy_environment.test"].Primary.ID
				for i := range values {
					if values[i].held == nil {
						values[i].held = map[string]any{"EnvironmentIds": []any{environment}}
					}
					paths[i] = values[i].collection + "/" + state.RootModule().Resources[values[i].address].Primary.ID
				}
				return nil
			},
		},
		resource.TestStep{
			PreConfig: func() {
				for i, value := range values {
					octopusDocument(t, paths[i], func(document map[string]any) {
						for property, held := range value.held {
							document[property] = held
						}
					})
				}
			},
			Config: config("after"),
			Check: func(state *terraform.State) error {
				for _, value := range values {
					if err := checkOctopusHolds(t, value.address, value.collection, value.held)(state); err != nil {
						return err
					}
				}
				return nil
			},
		},
		resource.TestStep{
			// The tags were assigned outside Terraform, which knows no order to delete them in.
			PreConfig: func() {
				for i, property := range map[int]string{0: "EnvironmentTags", 2: "ProjectTags", 3: "RunbookTags"} {
					octopusDocument(t, paths[i], func(document map[string]any) { document[property] = []any{} })
				}
			},
			Config: config("after"),
		},
	)
}

func TestAccProjectDeprecatedNamesReachOctopus(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(body string) string { return projectSettingsConfig(name, body) }
	policy := func(allow, excludeUnhealthy bool) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			held := octopusDocument(t, "projects/"+state.RootModule().Resources[projectSettingsPrefix].Primary.ID, nil)["ProjectConnectivityPolicy"].(map[string]any)
			if held["AllowDeploymentsToNoTargets"] != allow || held["ExcludeUnhealthyTargets"] != excludeUnhealthy {
				return fmt.Errorf("Octopus holds the policy %v", held)
			}
			return nil
		}
	}
	discrete := func(want bool) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(projectSettingsPrefix, "discrete_channel_release", fmt.Sprint(want)),
			resource.TestCheckResourceAttr(projectSettingsPrefix, "is_discrete_channel_release", fmt.Sprint(want)),
			checkOctopusHolds(t, projectSettingsPrefix, "projects", map[string]any{"DiscreteChannelRelease": want}),
		)
	}
	var id string

	runProjectSettingsTest(t,
		resource.TestStep{
			Config: config("allow_deployments_to_no_targets = true\ndiscrete_channel_release = true"),
			Check: resource.ComposeTestCheckFunc(policy(true, false), discrete(true), func(state *terraform.State) error {
				id = state.RootModule().Resources[projectSettingsPrefix].Primary.ID
				return nil
			}),
		},
		resource.TestStep{
			// The rest of the policy is not the attribute's to change.
			PreConfig: func() {
				octopusDocument(t, "projects/"+id, func(document map[string]any) {
					document["ProjectConnectivityPolicy"].(map[string]any)["ExcludeUnhealthyTargets"] = true
				})
			},
			Config: config("allow_deployments_to_no_targets = false\ndiscrete_channel_release = false"),
			Check:  resource.ComposeTestCheckFunc(policy(false, true), discrete(false)),
		},
		resource.TestStep{Config: config("is_discrete_channel_release = true"), Check: discrete(true)},
		resource.TestStep{
			Config:      config("allow_deployments_to_no_targets = true\nconnectivity_policy {\n  allow_deployments_to_no_targets = false\n}"),
			ExpectError: regexp.MustCompile("Conflicting values for allow_deployments_to_no_targets"),
		},
		resource.TestStep{
			Config: config("allow_deployments_to_no_targets = true\nconnectivity_policy {\n  allow_deployments_to_no_targets = true\n}"),
			Check:  policy(true, false),
		},
	)
}

func TestAccStepTemplateStepPackageIDHasNoEffect(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	address := "octopusdeploy_step_template.test"
	config := func(extra, script string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_step_template" "test" {
  name        = %q
  action_type = "Octopus.Script"
  packages    = []
  parameters  = []
  properties = {
    "Octopus.Action.Script.ScriptBody"   = %q
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "Bash"
  }
  %s
}
`, name, script, extra)
	}
	reports := func(value string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttr(address, "step_package_id", value)
	}

	droppedFieldsTest(t,
		resource.TestStep{Config: config("", "echo 1"), Check: reports("Octopus.Script")},
		resource.TestStep{ResourceName: address, ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: config(`step_package_id = "other"`, "echo 1"), Check: reports("other")},
		resource.TestStep{Config: config("", "echo 1"), ConfigPlanChecks: expectAction(address, plancheck.ResourceActionNoop)},
		resource.TestStep{Config: config("", "echo 2"), Check: reports("Octopus.Script")},
	)
}

func TestAccDeploymentTargetIgnoresReportedValues(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(cloudRegion, polling string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_cloud_region_deployment_target" "test" {
  name         = "%[1]s cloud"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
  %[2]s
}
resource "octopusdeploy_polling_tentacle_deployment_target" "test" {
  name         = "%[1]s polling"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
  tentacle_url = "poll://%[4]s/"
  %[3]s
}
`, name, cloudRegion, polling, strings.ToLower(name))
	}
	cloudRegion, polling := "octopusdeploy_cloud_region_deployment_target.test", "octopusdeploy_polling_tentacle_deployment_target.test"
	thumbprint := func(first string) string {
		return fmt.Sprintf(`thumbprint = "%s6203ED84246201C26A2F4360D7CBC36AC1D232D"`, first)
	}
	ignored := `
  operating_system = "TempleOS"
  shell_name       = "fish"
  shell_version    = "3"
  status           = "Online"
  status_summary   = "fine"
  uri              = "https://example.org"`

	droppedFieldsTest(t,
		// The check after each step fails when a value is planned again.
		resource.TestStep{Config: config(ignored+"\n"+thumbprint("9"), thumbprint("9"))},
		resource.TestStep{
			// The thumbprint of a polling Tentacle does reach Octopus.
			Config: config("", thumbprint("0")),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(cloudRegion, plancheck.ResourceActionNoop),
				plancheck.ExpectResourceAction(polling, plancheck.ResourceActionUpdate),
			}},
			Check: resource.TestMatchResourceAttr(polling, "thumbprint", regexp.MustCompile("^06203E")),
		},
	)
}

func TestAccDataSourcesReadTheNamedSpace(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	fixtures := fmt.Sprintf(`
resource "octopusdeploy_space" "other" {
  name                        = "TF-%[1]s"
  is_task_queue_stopped       = true
  space_managers_team_members = ["Users-1"]
}
resource "octopusdeploy_environment" "other" {
  name     = "%[1]s"
  space_id = octopusdeploy_space.other.id
}
resource "octopusdeploy_cloud_region_deployment_target" "other" {
  name         = "%[1]s other"
  space_id     = octopusdeploy_space.other.id
  environments = [octopusdeploy_environment.other.id]
  roles        = ["web"]
}
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_cloud_region_deployment_target" "test" {
  name         = "%[1]s own"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
}
data "octopusdeploy_deployment_targets" "other" {
  space_id     = octopusdeploy_space.other.id
  partial_name = "%[1]s"
  depends_on   = [octopusdeploy_cloud_region_deployment_target.other, octopusdeploy_cloud_region_deployment_target.test]
}
resource "octopusdeploy_polling_tentacle_deployment_target" "test" {
  name         = "%[1]s polling"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
  tentacle_url = "poll://%[2]s/"
  thumbprint   = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
}
data "octopusdeploy_machine" "test" {
  name = octopusdeploy_polling_tentacle_deployment_target.test.name
}
data "octopusdeploy_kubernetes_agent_workers" "other" {
  space_id = octopusdeploy_space.other.id
}
`, name, strings.ToLower(name))
	targets := "data.octopusdeploy_deployment_targets.other"

	droppedFieldsTest(t, resource.TestStep{
		Config: fixtures,
		Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(targets, "deployment_targets.#", "1"),
			resource.TestCheckResourceAttrPair(targets, "deployment_targets.0.id", "octopusdeploy_cloud_region_deployment_target.other", "id"),
			resource.TestCheckResourceAttrPair("data.octopusdeploy_machine.test", "id", "octopusdeploy_polling_tentacle_deployment_target.test", "id"),
			resource.TestCheckResourceAttr("data.octopusdeploy_machine.test", "thumbprint", "96203ED84246201C26A2F4360D7CBC36AC1D232D"),
		),
	})
}

func TestAccNullElementIsRefused(t *testing.T) {
	t.Parallel()
	for name, config := range map[string]string{
		"account scope": `resource "octopusdeploy_username_password_account" "test" {
  name         = "null"
  username     = "user"
  environments = ["Environments-1", null]
}`,
		"tag set scope": `resource "octopusdeploy_tag_set" "test" {
  name   = "null"
  scopes = ["Tenant", null]
}`,
		"library variable set": projectSettingsConfig("null", "included_library_variable_sets = [null]"),
		"project tag":          projectSettingsConfig("null", "project_tags = [null]"),
	} {
		t.Run(name, func(t *testing.T) {
			droppedFieldsTest(t, resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile("must not contain null elements")})
		})
	}
}

// The create used to answer with a warning and a state that Terraform refused.
func TestAccRunbookInAVersionControlledProject(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	repository := strings.ToLower(name)
	server.createRepository(repository)
	project := projectSettingsConfig(name, server.block(repository, "main"))
	runbook := `
resource "octopusdeploy_runbook" "test" {
  name       = "in git"
  project_id = octopusdeploy_project.test.id
}`
	var id string

	runProjectSettingsTest(t,
		resource.TestStep{Config: project, Check: func(state *terraform.State) error {
			id = state.RootModule().Resources[projectSettingsPrefix].Primary.ID
			return nil
		}},
		resource.TestStep{
			PreConfig: func() {
				project := octopusDocument(t, "projects/"+id, nil)
				if project["PersistenceSettings"].(map[string]any)["ConversionState"].(map[string]any)["RunbooksAreInGit"] == true {
					return // Newer servers convert the runbooks together with the project.
				}
				path := fmt.Sprintf("/api/%s/projects/%s/git/migrate-runbooks", project["SpaceId"], id)
				request, err := http.NewRequest(http.MethodPost, path, strings.NewReader(`{"CommitMessage": "runbooks", "Branch": "main"}`))
				require.NoError(t, err)
				response, err := octoClient.HttpSession().DoRawRequest(request)
				require.NoError(t, err)
				defer response.Body.Close()
				require.Equal(t, http.StatusOK, response.StatusCode)
			},
			Config:      project + runbook,
			ExpectError: regexp.MustCompile("Unable to create a runbook in a version controlled project"),
		},
		resource.TestStep{Config: project},
	)
}
