package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

func TestFlattenGitTriggerForDataSourceReportsTheChannelFromTheAction(t *testing.T) {
	trigger := newTestProjectTrigger("ProjectTriggers-1", "git",
		actions.NewCreateReleaseAction("Channels-7"),
		filters.NewGitTriggerFilter([]filters.GitTriggerSource{
			{
				DeploymentActionSlug: "build-step",
				GitDependencyName:    "my_lib",
				IncludeFilePaths:     []string{"src/one"},
				ExcludeFilePaths:     []string{"docs/two"},
			},
		}))

	attributes := flattenGitTriggerForDataSource(trigger).Attributes()

	requireTriggerString(t, attributes, "id", "ProjectTriggers-1")
	requireTriggerString(t, attributes, "description", "a description")
	requireTriggerString(t, attributes, "channel_id", "Channels-7")

	sources, ok := attributes["sources"].(types.List)
	require.True(t, ok)
	require.Len(t, sources.Elements(), 1)

	source := sources.Elements()[0].(types.Object).Attributes()
	requireTriggerString(t, source, "deployment_action_slug", "build-step")
	requireTriggerString(t, source, "git_dependency_name", "my_lib")
	requireTriggerStrings(t, source, "include_file_paths", []string{"src/one"})
	requireTriggerStrings(t, source, "exclude_file_paths", []string{"docs/two"})
}

// A source that watches the whole repository has no dependency name and no path
// filters, which Octopus answers as empty collections rather than absence.
func TestFlattenGitTriggerForDataSourceReportsAWholeRepositorySource(t *testing.T) {
	trigger := newTestProjectTrigger("ProjectTriggers-2", "whole repository",
		actions.NewCreateReleaseAction(""),
		filters.NewGitTriggerFilter([]filters.GitTriggerSource{{DeploymentActionSlug: "build-step"}}))

	attributes := flattenGitTriggerForDataSource(trigger).Attributes()
	requireTriggerString(t, attributes, "channel_id", "")

	source := attributes["sources"].(types.List).Elements()[0].(types.Object).Attributes()
	requireTriggerString(t, source, "git_dependency_name", "")
	requireTriggerEmptyList(t, source, "include_file_paths")
	requireTriggerEmptyList(t, source, "exclude_file_paths")
}

func TestAccDataSourceGitTriggers(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	dataSource := fmt.Sprintf("data.octopusdeploy_git_triggers.%s_all", resourceID)
	firstTrigger := "octopusdeploy_git_trigger." + resourceID + "_first"
	secondTrigger := "octopusdeploy_git_trigger." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// A project holding two Git triggers answers both, in name order, with
			// the channel of the action and the sources of the filter.
			{
				Config: testAccGitTriggerFixtures(resourceID) + testAccDataSourceGitTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(dataSource),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.#", "2"),
					resource.TestCheckResourceAttrPair(dataSource, "git_triggers.0.id", firstTrigger, "id"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.name", resourceID+" first"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.description", "watches two dependencies"),
					resource.TestCheckResourceAttrPair(dataSource, "git_triggers.0.channel_id", "octopusdeploy_channel."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.is_disabled", "false"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.#", "2"),
					resource.TestCheckResourceAttrPair(dataSource, "git_triggers.0.sources.0.deployment_action_slug", "octopusdeploy_process_step."+resourceID, "slug"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.0.git_dependency_name", "my_lib"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.0.include_file_paths.#", "1"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.0.include_file_paths.0", "src/one"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.0.exclude_file_paths.#", "1"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.0.exclude_file_paths.0", "docs/two"),
					// A source with no path filters keeps an empty list, which is
					// what distinguishes it from a source that filters paths.
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.1.git_dependency_name", "other_lib"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.1.include_file_paths.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.0.sources.1.exclude_file_paths.#", "0"),

					resource.TestCheckResourceAttrPair(dataSource, "git_triggers.1.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.1.description", ""),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.1.is_disabled", "true"),
					resource.TestCheckResourceAttr(dataSource, "git_triggers.1.sources.#", "1"),
				),
			},
			// The exact name, partial name and id filters narrow the same project.
			{
				Config: testAccGitTriggerFixtures(resourceID) +
					testAccDataSourceGitTriggersByNameConfig(resourceID) +
					testAccDataSourceGitTriggersByPartialNameConfig(resourceID) +
					testAccDataSourceGitTriggersByIDConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_name", resourceID), "git_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_name", resourceID), "git_triggers.0.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_partial", resourceID), "git_triggers.#", "2"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_id", resourceID), "git_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_id", resourceID), "git_triggers.0.id", firstTrigger, "id"),
				),
			},
			// A trigger belongs to one project, so the second fixture project
			// answers with an empty list even though the space holds both.
			{
				Config: testAccGitTriggerFixtures(resourceID) + testAccDataSourceGitTriggersInOtherProjectConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_other", resourceID)),
					// An empty result is an empty list rather than a null one, which
					// is what answers the # attribute at all.
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_git_triggers.%[1]s_other", resourceID), "git_triggers.#", "0"),
				),
			},
			// The other four trigger kinds live in the same collection but are not
			// reported here.
			{
				Config: testAccGitTriggerFixtures(resourceID) + testAccOtherTriggerKindsConfig(resourceID) + testAccDataSourceGitTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSource, "git_triggers.#", "2"),
				),
			},
		},
	})
}

// testAccGitTriggerFixtures creates a project whose deployment process has a step
// with two git dependencies - the only actions a Git trigger may name - plus two
// Git triggers, one watching both dependencies and one watching a single
// dependency and disabled.
func testAccGitTriggerFixtures(resourceID string) string {
	return testAccTriggerProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_channel" "%[1]s" {
  name       = "%[1]s-channel"
  project_id = octopusdeploy_project.%[1]s.id
}

# Octopus allows a channel only one Git trigger.
resource "octopusdeploy_channel" "%[1]s_second" {
  name       = "%[1]s-second-channel"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_project" "%[1]s_other" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "%[1]s-other"
  project_group_id = octopusdeploy_project_group.%[1]s.id
}

resource "octopusdeploy_process" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process_step" "%[1]s" {
  process_id = octopusdeploy_process.%[1]s.id
  name       = "%[1]s step"
  slug       = "%[1]s-step"
  type       = "Octopus.Script"

  git_dependencies = {
    my_lib = {
      repository_uri       = "https://github.com/octopus/demo.git"
      default_branch       = "main"
      git_credential_type  = "Anonymous"
      github_connection_id = ""
    }
    other_lib = {
      repository_uri       = "https://github.com/octopus/other.git"
      default_branch       = "main"
      git_credential_type  = "Anonymous"
      github_connection_id = ""
    }
  }

  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host hello"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
  }
}

resource "octopusdeploy_git_trigger" "%[1]s_first" {
  name        = "%[1]s first"
  description = "watches two dependencies"
  project_id  = octopusdeploy_project.%[1]s.id
  channel_id  = octopusdeploy_channel.%[1]s.id

  sources = [
    {
      deployment_action_slug = octopusdeploy_process_step.%[1]s.slug
      git_dependency_name    = "my_lib"
      include_file_paths     = ["src/one"]
      exclude_file_paths     = ["docs/two"]
    },
    {
      deployment_action_slug = octopusdeploy_process_step.%[1]s.slug
      git_dependency_name    = "other_lib"
      include_file_paths     = []
      exclude_file_paths     = []
    },
  ]
}

resource "octopusdeploy_git_trigger" "%[1]s_second" {
  name        = "%[1]s second"
  project_id  = octopusdeploy_project.%[1]s.id
  channel_id  = octopusdeploy_channel.%[1]s_second.id
  is_disabled = true

  sources = [
    {
      deployment_action_slug = octopusdeploy_process_step.%[1]s.slug
      git_dependency_name    = "my_lib"
      include_file_paths     = []
      exclude_file_paths     = []
    },
  ]
}
`, resourceID)
}

// testAccOtherTriggerKindsConfig adds one trigger of another kind to the same
// project, so the assertions can show that a data source reports only its own
// kind even though Octopus keeps every trigger in one collection.
func testAccOtherTriggerKindsConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_project_deployment_target_trigger" "%[1]s_other_kind" {
  name         = "%[1]s zzz other kind"
  project_id   = octopusdeploy_project.%[1]s.id
  event_groups = ["Machine"]
}
`, resourceID)
}

func testAccDataSourceGitTriggersConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_git_triggers" "%[1]s_all" {
  project_id = octopusdeploy_project.%[1]s.id

  depends_on = [
    octopusdeploy_git_trigger.%[1]s_first,
    octopusdeploy_git_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceGitTriggersByNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_git_triggers" "%[1]s_name" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s second"

  depends_on = [
    octopusdeploy_git_trigger.%[1]s_first,
    octopusdeploy_git_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceGitTriggersByPartialNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_git_triggers" "%[1]s_partial" {
  project_id   = octopusdeploy_project.%[1]s.id
  partial_name = "%[1]s"

  depends_on = [
    octopusdeploy_git_trigger.%[1]s_first,
    octopusdeploy_git_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceGitTriggersByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_git_triggers" "%[1]s_id" {
  project_id = octopusdeploy_project.%[1]s.id
  ids        = [octopusdeploy_git_trigger.%[1]s_first.id]
}
`, resourceID)
}

func testAccDataSourceGitTriggersInOtherProjectConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_git_triggers" "%[1]s_other" {
  project_id = octopusdeploy_project.%[1]s_other.id

  depends_on = [
    octopusdeploy_git_trigger.%[1]s_first,
    octopusdeploy_git_trigger.%[1]s_second,
  ]
}
`, resourceID)
}
