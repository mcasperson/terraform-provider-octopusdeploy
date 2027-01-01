package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

func TestFlattenExternalFeedCreateReleaseTriggerForDataSourceSeparatesThePrimaryPackage(t *testing.T) {
	action := actions.NewCreateReleaseAction("Channels-6")

	trigger := newTestProjectTrigger("ProjectTriggers-1", "feed",
		action,
		filters.NewFeedTriggerFilter([]packages.DeploymentActionSlugPackage{
			{DeploymentActionSlug: "install", PackageReference: ""},
			{DeploymentActionSlug: "install", PackageReference: "console.one"},
			{DeploymentActionSlug: "worker", PackageReference: "tools.two"},
		}))

	attributes := flattenExternalFeedCreateReleaseTriggerForDataSource(trigger).Attributes()

	requireTriggerString(t, attributes, "channel_id", "Channels-6")

	// A package entry whose reference is empty is the action's primary package,
	// which the resource writes as a separate block, so the read splits them the
	// same way rather than reporting one list an author has to re-split.
	primary := attributes["primary_package"].(types.List)
	require.Len(t, primary.Elements(), 1)
	primaryEntry := primary.Elements()[0].(types.Object).Attributes()
	requireTriggerString(t, primaryEntry, "deployment_action_slug", "install")

	packages := attributes["package"].(types.List)
	require.Len(t, packages.Elements(), 2)
	first := packages.Elements()[0].(types.Object).Attributes()
	requireTriggerString(t, first, "deployment_action_slug", "install")
	requireTriggerString(t, first, "package_reference", "console.one")
	second := packages.Elements()[1].(types.Object).Attributes()
	requireTriggerString(t, second, "deployment_action_slug", "worker")
	requireTriggerString(t, second, "package_reference", "tools.two")
}

func TestFlattenExternalFeedCreateReleaseTriggerForDataSourceReportsNoPackagesAsEmptyLists(t *testing.T) {
	trigger := newTestProjectTrigger("ProjectTriggers-2", "feed",
		actions.NewCreateReleaseAction(""),
		filters.NewFeedTriggerFilter(nil))

	attributes := flattenExternalFeedCreateReleaseTriggerForDataSource(trigger).Attributes()

	requireTriggerEmptyList(t, attributes, "primary_package")
	requireTriggerEmptyList(t, attributes, "package")
}

func TestAccDataSourceExternalFeedCreateReleaseTriggers(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	dataSource := fmt.Sprintf("data.octopusdeploy_external_feed_create_release_triggers.%s_all", resourceID)
	firstTrigger := "octopusdeploy_external_feed_create_release_trigger." + resourceID + "_first"
	secondTrigger := "octopusdeploy_external_feed_create_release_trigger." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccExternalFeedCreateReleaseTriggerFixtures(resourceID) + testAccDataSourceExternalFeedCreateReleaseTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(dataSource),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.#", "2"),

					// The trigger that watches the step's primary package reports it in
					// primary_package, because Octopus records that entry with an
					// empty package reference.
					resource.TestCheckResourceAttrPair(dataSource, "external_feed_create_release_triggers.0.id", firstTrigger, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "external_feed_create_release_triggers.0.channel_id", "octopusdeploy_channel."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.0.is_disabled", "false"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.0.primary_package.#", "1"),
					resource.TestCheckResourceAttrPair(dataSource, "external_feed_create_release_triggers.0.primary_package.0.deployment_action_slug", "octopusdeploy_process_step."+resourceID, "slug"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.0.package.#", "0"),

					// The trigger that watches a referenced package reports it in
					// package, under the same action slug.
					resource.TestCheckResourceAttrPair(dataSource, "external_feed_create_release_triggers.1.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.1.is_disabled", "true"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.1.primary_package.#", "0"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.1.package.#", "1"),
					resource.TestCheckResourceAttrPair(dataSource, "external_feed_create_release_triggers.1.package.0.deployment_action_slug", "octopusdeploy_process_step."+resourceID, "slug"),
					resource.TestCheckResourceAttr(dataSource, "external_feed_create_release_triggers.1.package.0.package_reference", "console.two"),
				),
			},
			// A project with no feed trigger reports an empty list, and the triggers
			// of the other kinds are not reported here.
			{
				Config: testAccExternalFeedCreateReleaseTriggerFixtures(resourceID) + testAccDataSourceExternalFeedCreateReleaseTriggersInOtherProjectConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(fmt.Sprintf("data.octopusdeploy_external_feed_create_release_triggers.%[1]s_other", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_external_feed_create_release_triggers.%[1]s_other", resourceID), "external_feed_create_release_triggers.#", "0"),
				),
			},
		},
	})
}

// testAccExternalFeedCreateReleaseTriggerFixtures creates a project whose
// deployment process has a step built from a package - the only kind of action an
// external feed trigger may watch - plus two triggers: one watching the step's
// primary package and one watching one of its named packages.
func testAccExternalFeedCreateReleaseTriggerFixtures(resourceID string) string {
	return testAccTriggerProjectFixtures(resourceID) + fmt.Sprintf(`
data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_channel" "%[1]s" {
  name       = "%[1]s-channel"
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

  execution_properties = {
    "Octopus.Action.Script.ScriptSource"   = "Package"
    "Octopus.Action.Script.ScriptFileName" = "entry.ps1"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
  }

  # A step built from a package names one primary package, which a feed trigger
  # may watch without a package reference, and any number of referenced packages,
  # which it watches by name.
  primary_package = {
    package_id           = "console.one"
    feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
    acquisition_location = "Server"
  }

  packages = {
    "console.two" = {
      package_id           = "console.two"
      feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
      acquisition_location = "Server"
      properties = {
        "Extract" = "True"
      }
    }
  }
}

resource "octopusdeploy_external_feed_create_release_trigger" "%[1]s_first" {
  name        = "%[1]s first"
  project_id  = octopusdeploy_project.%[1]s.id
  space_id    = octopusdeploy_project.%[1]s.space_id
  channel_id  = octopusdeploy_channel.%[1]s.id

  primary_package {
    deployment_action_slug = octopusdeploy_process_step.%[1]s.slug
  }
}

resource "octopusdeploy_external_feed_create_release_trigger" "%[1]s_second" {
  name        = "%[1]s second"
  project_id  = octopusdeploy_project.%[1]s.id
  space_id    = octopusdeploy_project.%[1]s.space_id
  channel_id  = octopusdeploy_channel.%[1]s.id
  is_disabled = true

  package {
    deployment_action_slug = octopusdeploy_process_step.%[1]s.slug
    package_reference      = "console.two"
  }
}
`, resourceID)
}

func testAccDataSourceExternalFeedCreateReleaseTriggersConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_external_feed_create_release_triggers" "%[1]s_all" {
  project_id = octopusdeploy_project.%[1]s.id

  depends_on = [
    octopusdeploy_external_feed_create_release_trigger.%[1]s_first,
    octopusdeploy_external_feed_create_release_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceExternalFeedCreateReleaseTriggersInOtherProjectConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_external_feed_create_release_triggers" "%[1]s_other" {
  project_id = octopusdeploy_project.%[1]s_other.id
}
`, resourceID)
}
