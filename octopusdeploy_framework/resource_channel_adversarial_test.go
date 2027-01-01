package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/channels"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const channelAddress = "octopusdeploy_channel.test"

// channelHCL describes a project with a step that has the packages app and db, and a step with a primary package. The
// channel comes from channelBlock.
func channelHCL(name string, blocks ...string) string {
	return fmt.Sprintf(`
data "octopusdeploy_feeds" "built_in" {
  feed_type = "BuiltIn"
}
resource "octopusdeploy_lifecycle" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_project_group" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_project" "test" {
  name             = "%[1]s"
  lifecycle_id     = octopusdeploy_lifecycle.test.id
  project_group_id = octopusdeploy_project_group.test.id
}
resource "octopusdeploy_tag_set" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_tag" "test" {
  name       = "One"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.test.id
}
resource "octopusdeploy_process" "test" {
  project_id = octopusdeploy_project.test.id
}
resource "octopusdeploy_process_step" "script" {
  process_id = octopusdeploy_process.test.id
  name       = "script"
  type       = "Octopus.Script"
  properties = { "Octopus.Action.TargetRoles" = "web" }
  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "Bash"
    "Octopus.Action.Script.ScriptBody"   = "echo"
  }
  packages = {
    app = { package_id = "app", feed_id = data.octopusdeploy_feeds.built_in.feeds[0].id }
    db  = { package_id = "db", feed_id = data.octopusdeploy_feeds.built_in.feeds[0].id }
  }
}
resource "octopusdeploy_process_step" "package" {
  process_id      = octopusdeploy_process.test.id
  name            = "package"
  type            = "Octopus.TentaclePackage"
  properties      = { "Octopus.Action.TargetRoles" = "web" }
  primary_package = { package_id = "app", feed_id = data.octopusdeploy_feeds.built_in.feeds[0].id }
  depends_on      = [octopusdeploy_process_step.script]
}
%[2]s
`, name, strings.Join(blocks, "\n"))
}

func channelBlock(label string, attributes ...string) string {
	project := "project_id = octopusdeploy_project.test.id"
	if strings.Contains(strings.Join(attributes, "\n"), "project_id =") {
		project = ""
	}
	return fmt.Sprintf(`
resource "octopusdeploy_channel" "%s" {
  depends_on = [octopusdeploy_process_step.package, octopusdeploy_tag.test]
  %s
  %s
}`, label, project, strings.Join(attributes, "\n  "))
}

func channelRuleBlock(step, reference, conditions string) string {
	if reference != "" {
		reference = fmt.Sprintf("package_reference = %q", reference)
	}
	return fmt.Sprintf("rule {\n %s\n action_package {\n deployment_action = %q\n %s\n }\n }", conditions, step, reference)
}

func channelTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testChannelDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func channelPlan(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(channelAddress, action)}, checks...)}
}

func saveChannelID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(channelAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

func holdsChannel(t *testing.T, id *string, check func(channel map[string]any) error) resource.TestCheckFunc {
	return func(*terraform.State) error { return check(octopusDocument(t, "channels/"+*id, nil)) }
}

func firstChannelRule(channel map[string]any) map[string]any {
	return channel["Rules"].([]any)[0].(map[string]any)
}

// A plan did not show a version filter that was added in Octopus, and every update removed it.
func TestAccChannelShowsTheVersionFilter(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	config := func(channel, conditions string) string {
		return channelHCL(name, channelBlock("test", fmt.Sprintf("name = %q", channel), channelRuleBlock("package", "", conditions)))
	}
	channelTest(t,
		resource.TestStep{Config: config("one", `version_range = "[1.0,2.0)"`), Check: saveChannelID(&id)},
		resource.TestStep{
			PreConfig: func() {
				octopusDocument(t, "channels/"+id, func(channel map[string]any) {
					firstChannelRule(channel)["VersioningStrategy"] = "MostRecentlyPublished"
					firstChannelRule(channel)["VersionTagRegex"] = `^1\.5`
				})
			},
			RefreshState: true, ExpectNonEmptyPlan: true,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(channelAddress, "rule.0.versioning_strategy", "MostRecentlyPublished"),
				resource.TestCheckResourceAttr(channelAddress, "rule.0.version_tag_regex", `^1\.5`)),
		},
		resource.TestStep{
			Config: config("two", `versioning_strategy = "mostrecentlypublished"
version_tag_regex = "^1\\.5"`),
			Check: holdsChannel(t, &id, func(channel map[string]any) error {
				if rule := firstChannelRule(channel); rule["VersioningStrategy"] != "MostRecentlyPublished" || rule["VersionTagRegex"] != `^1\.5` {
					return fmt.Errorf("Octopus holds the rule %v", rule)
				}
				return nil
			}),
		},
		resource.TestStep{ResourceName: channelAddress, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"rule.0.versioning_strategy"},
			ImportStateIdFunc: func(*terraform.State) (string, error) { return octoClient.GetSpaceID() + ":" + id, nil }},
	)
}

// Octopus stores these rules without an error and never applies them, so that every version was allowed.
func TestAccChannelRefusesRulesThatNeverApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	refused := func(step, reference, expected string) resource.TestStep {
		return resource.TestStep{
			Config:      channelHCL(name, channelBlock("test", `name = "one"`, channelRuleBlock(step, reference, `version_range = "[1.0,2.0)"`))),
			ExpectError: regexp.MustCompile(expected),
		}
	}
	channelTest(t,
		refused("script", "", `(?s)has\s+no\s+primary\s+package`),
		refused("script", "nope", `(?s)has\s+no\s+package\s+"nope"`),
		refused("package", "app", `(?s)has\s+no\s+package\s+"app"`),
		resource.TestStep{
			Config:           channelHCL(name, channelBlock("test", `name = "one"`, channelRuleBlock("script", "APP", `version_range = " [1.0,2.0) "`), channelRuleBlock("package", "", `tag = "^$"`))),
			ConfigPlanChecks: channelPlan(plancheck.ResourceActionCreate),
			Check:            resource.TestCheckResourceAttr(channelAddress, "rule.#", "2"),
		},
	)
}

// An update removed everything that was set in Octopus and that the configuration leaves out, without showing it in the plan.
func TestAccChannelUpdateKeepsWhatWasAddedAfterThePlan(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	isLimited := func(expected bool) resource.TestCheckFunc {
		return holdsChannel(t, &id, func(channel map[string]any) error {
			for attribute, isSet := range map[string]bool{
				"LifecycleId": channel["LifecycleId"] != nil, "TenantTags": len(channel["TenantTags"].([]any)) == 1,
				"Rules": len(channel["Rules"].([]any)) == 1, "CustomFieldDefinitions": len(channel["CustomFieldDefinitions"].([]any)) == 1,
				"Description": channel["Description"] == "written in Octopus",
			} {
				if isSet != expected {
					return fmt.Errorf("Octopus holds %s = %v", attribute, channel[attribute])
				}
			}
			if channel["IsDefault"] != true {
				return fmt.Errorf("the channel is not the default any more")
			}
			return nil
		})
	}
	channelTest(t,
		resource.TestStep{Config: channelHCL(name, channelBlock("test", `name = "one"`)), Check: saveChannelID(&id)},
		resource.TestStep{
			Config: channelHCL(name, channelBlock("test", `name = "two"`)),
			ConfigPlanChecks: channelPlan(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				octopusDocument(t, "channels/"+id, func(channel map[string]any) {
					project := octopusDocument(t, "projects/"+channel["ProjectId"].(string), nil)
					channel["LifecycleId"] = project["LifecycleId"]
					channel["TenantTags"] = []any{name + "/One"}
					channel["Rules"] = []any{map[string]any{"VersionRange": "[1.0]", "ActionPackages": []any{map[string]any{"DeploymentAction": "package"}}}}
					channel["CustomFieldDefinitions"] = []any{map[string]any{"FieldName": "a", "Description": "b"}}
					channel["Description"] = "written in Octopus"
					channel["IsDefault"] = true
				})
				return nil
			})),
			Check:              isLimited(true),
			ExpectNonEmptyPlan: true, // The plan shows them now, and the next apply removes them
		},
		resource.TestStep{Config: channelHCL(name, channelBlock("test", `name = "two"`)), Check: isLimited(false)},
	)
}

// Both applies succeeded and took the default channel away from the other one, for ever.
func TestAccChannelRefusesTwoDefaults(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	const project = `project_id = "Projects-1"`
	channelTest(t, resource.TestStep{
		Config:      channelHCL(name, channelBlock("test", project, `name = "one"`, `is_default = true`), channelBlock("other", project, `name = "two"`, `is_default = true`)),
		PlanOnly:    true,
		ExpectError: regexp.MustCompile(`Two channels cannot both be the default`),
	})
}

// Octopus refuses to delete a default channel, which also stopped the destroy of its project.
func TestAccChannelDestroysTheDefaultChannel(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	isDefault := func(expected string) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			project := s.RootModule().Resources["octopusdeploy_project.test"].Primary.ID
			for _, item := range octopusDocument(t, "projects/"+project+"/channels", nil)["Items"].([]any) {
				if channel := item.(map[string]any); (channel["Name"] == expected) != channel["IsDefault"].(bool) {
					return fmt.Errorf("the channel %v has IsDefault = %v, expected %s to be the default", channel["Name"], channel["IsDefault"], expected)
				}
			}
			return nil
		}
	}
	other := channelBlock("other", `name = "two"`)
	channelTest(t,
		resource.TestStep{Config: channelHCL(name, channelBlock("test", `name = "one"`, `is_default = true`), other), Check: resource.ComposeTestCheckFunc(saveChannelID(&id), isDefault("one"))},
		// The next default channel is written in the same apply.
		resource.TestStep{Config: channelHCL(name, channelBlock("other", `name = "two"`, `is_default = true`)), Check: isDefault("two")},
		resource.TestStep{Config: channelHCL(name), Check: isDefault("Default")},
		// The destroy at the end has to delete a default channel together with the project.
		resource.TestStep{Config: channelHCL(name, channelBlock("test", `name = "one"`, `is_default = true`), other)},
	)
}

// Octopus answers these values in another form, which failed the apply after the channel was created.
func TestAccChannelKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	attributes := []string{
		`project_id = lower(octopusdeploy_project.test.id)`, `lifecycle_id = lower(octopusdeploy_lifecycle.test.id)`, `type = "lifecycle"`,
		`name = " one "`, `description = " text "`, fmt.Sprintf(`tenant_tags = ["%s/ONE"]`, strings.ToUpper(name)), `custom_field_definitions = []`,
		`parent_environment_id = ""`, `ephemeral_environment_name_template = ""`,
	}
	config := channelHCL(name, channelBlock("test", append(attributes, channelRuleBlock("package", "", "version_range = \" 1.0 \"\n tag = \"\""))...))
	channelTest(t,
		resource.TestStep{Config: config, Check: resource.TestCheckResourceAttr(channelAddress, "name", " one ")},
		resource.TestStep{Config: config, ConfigPlanChecks: channelPlan(plancheck.ResourceActionNoop)},
	)
}

// Changing the project was sent as an update. Octopus kept the channel where it was and removed its lifecycle.
func TestAccChannelMovesToAnotherProject(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	other := `
resource "octopusdeploy_project" "other" {
  name             = "` + name + ` other"
  lifecycle_id     = octopusdeploy_lifecycle.test.id
  project_group_id = octopusdeploy_project_group.test.id
}`
	channelTest(t,
		resource.TestStep{Config: channelHCL(name, other, channelBlock("test", `name = "one"`)), Check: saveChannelID(&id)},
		resource.TestStep{
			Config:           channelHCL(name, other, channelBlock("test", `name = "one"`, `project_id = octopusdeploy_project.other.id`)),
			ConfigPlanChecks: channelPlan(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttrPair(channelAddress, "project_id", "octopusdeploy_project.other", "id"),
		},
	)
}

func TestAccChannelRefusesValuesWhilePlanning(t *testing.T) {
	t.Parallel()
	refused := func(expected string, attributes ...string) resource.TestStep {
		return resource.TestStep{
			Config:      fmt.Sprintf("resource \"octopusdeploy_channel\" \"test\" {\n project_id = \"Projects-1\"\n %s\n}", strings.Join(attributes, "\n")),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(expected),
		}
	}
	const one, ephemeral = `name = "one"`, `type = "EphemeralEnvironment"`
	channelTest(t,
		refused(`must\s+not\s+be\s+blank`, `name = " "`),
		refused("does\\s+not\\s+accept", `name = "All"`),
		refused(`at\s+most\s+200`, fmt.Sprintf("name = %q", strings.Repeat("a", 201))),
		refused(`ID\s+of\s+a\s+space`, one, `space_id = "Spaces-1/../Spaces-2"`),
		refused(`Null Set Element`, one, `tenant_tags = [null]`),
		refused(`Blank Git reference`, one, `git_reference_rules = [""]`),
		refused(`at\s+least\s+1`, one, `git_resource_rules = [{ rules = [], git_dependency_actions = [] }]`),
		refused(`Two custom fields have the same name`, one, `custom_field_definitions = [{ field_name = "a", description = "" }, { field_name = "A", description = "" }]`),
		refused(`The rule has no condition`, one, channelRuleBlock("a", "", `versioning_strategy = "SemVer"`)),
		refused(`The rule names no package`, one, "rule {\n version_range = \"1.0\"\n}"),
		refused(`The rule names no step`, one, channelRuleBlock("", "", `version_range = "1.0"`)),
		refused(`needs\s+a\s+parent_environment_id`, one, ephemeral),
		refused(`has\s+no\s+lifecycle_id`, one, ephemeral, `parent_environment_id = "Environments-1"`, `lifecycle_id = "Lifecycles-1"`),
		refused(`does not fit the type`, one, `parent_environment_id = "Environments-1"`),
		refused(`does not fit the type`, one, `ephemeral_environment_name_template = "a"`),
	)
}

// Removing the template failed, because Octopus needs it while it creates the environments by itself.
func TestAccChannelEphemeralEnvironmentTemplate(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	TestAccPreCheck(t)
	parent := fmt.Sprintf("parent_environment_id = %q", newParentEnvironment(t, name+" parent"))
	config := func(template string) string {
		return channelHCL(name, channelBlock("test", `name = "one"`, `type = "EphemeralEnvironment"`, parent, template))
	}
	creates := func(template any) resource.TestCheckFunc {
		return holdsChannel(t, &id, func(channel map[string]any) error {
			if channel["EphemeralEnvironmentNameTemplate"] != template || channel["AutomaticEphemeralEnvironmentDeployments"] != (template != nil) {
				return fmt.Errorf("Octopus holds the template %v and %v", channel["EphemeralEnvironmentNameTemplate"], channel["AutomaticEphemeralEnvironmentDeployments"])
			}
			return nil
		})
	}
	const template = `ephemeral_environment_name_template = "a"`
	channelTest(t,
		resource.TestStep{Config: config(template), Check: resource.ComposeTestCheckFunc(saveChannelID(&id), creates("a"))},
		resource.TestStep{Config: config(""), Check: creates(nil)},
		resource.TestStep{Config: config(template), Check: creates("a")},
	)
}

func newParentEnvironment(t *testing.T, name string) string {
	t.Helper()
	address := fmt.Sprintf("/api/%s/parentEnvironments", octoClient.GetSpaceID())
	created, err := newclient.Post[struct {
		ID string `json:"Id"`
	}](octoClient.HttpSession(), address, map[string]string{"Name": name})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, newclient.Delete(octoClient.HttpSession(), address+"/"+created.ID)) })
	return created.ID
}

// The rules of a version controlled project cannot be compared with its process, which can differ between the branches.
func TestAccChannelOfAVersionControlledProject(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	name, id := projectSettingsName(), ""
	server.createRepository(name)
	config := func(attributes ...string) string {
		return projectSettingsConfig(name, server.block(name, "main")) + fmt.Sprintf("\nresource \"octopusdeploy_channel\" \"test\" {\n name = \"one\"\n project_id = %s.id\n %s\n}", projectSettingsPrefix, strings.Join(attributes, "\n"))
	}
	rules := []string{
		`git_reference_rules = ["refs/heads/main"]`,
		`git_resource_rules = [{ rules = ["refs/heads/main"], git_dependency_actions = [{ deployment_action_slug = "a", git_dependency_name = "" }] }]`,
		channelRuleBlock("a", "b", `version_range = "[1.0,2.0)"`),
	}
	channelTest(t,
		resource.TestStep{Config: config(rules...), Check: saveChannelID(&id)},
		resource.TestStep{Config: config(rules...), ConfigPlanChecks: channelPlan(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: config(), Check: holdsChannel(t, &id, func(channel map[string]any) error {
			if len(channel["GitReferenceRules"].([]any))+len(channel["GitResourceRules"].([]any))+len(channel["Rules"].([]any)) != 0 {
				return fmt.Errorf("Octopus still holds rules: %v", channel)
			}
			return nil
		})},
	)
}

func TestAccChannelDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	channelTest(t,
		resource.TestStep{Config: channelHCL(name, channelBlock("test", `name = "one"`)), Check: saveChannelID(&id)},
		resource.TestStep{
			Config: channelHCL(name),
			ConfigPlanChecks: channelPlan(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return channels.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
			Check: func(*terraform.State) error {
				if _, err := channels.GetByID(octoClient, octoClient.GetSpaceID(), id); !errors.IsNotFound(err) {
					return fmt.Errorf("expected the channel to be gone, got %v", err)
				}
				return nil
			},
		},
	)
}

func TestChannelPackageProblem(t *testing.T) {
	type held = struct{ ID, Name string }
	actions := []channelAction{
		{ID: "1", Name: "primary", Packages: []held{{"p1", ""}}},
		{ID: "2", Name: "named", Packages: []held{{"p2", "app"}, {"p3", "db"}}},
		{ID: "3", Name: "none"},
	}
	for _, test := range []struct{ step, reference, expected string }{
		{"primary", "", ""}, {"named", "app", ""}, {"named", "APP", ""}, {"none", "", ""}, {"none", "a", ""}, {"Primary", "", ""}, {"missing", "", ""},
		{"1", "", `is the ID of the step "primary"`},
		{"named", "p3", `is the ID of the package "db"`},
		{"named", "", `Set package_reference to one of "app", "db"`},
		{"primary", "nope", "Leave package_reference out"},
		{"named", "nope", `It has "app", "db".`},
	} {
		problem := channelPackageProblem(actions, test.step, test.reference)
		require.Equal(t, test.expected == "", problem == "", "%v: %s", test, problem)
		require.Contains(t, problem, test.expected)
	}
}
