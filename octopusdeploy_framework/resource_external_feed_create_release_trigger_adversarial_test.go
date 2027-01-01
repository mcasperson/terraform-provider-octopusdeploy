package octopusdeploy_framework

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The guards in octopusdeploy/external_feed_trigger_guards.go only warn, and the
// acceptance framework cannot read a warning, so these tests pin the two things a
// warning must never do: break a valid apply, and lose the watched packages. The
// happy path is the control - no existing test watches a real package, so nothing
// else would notice a false positive.

// TestAccOctopusDeployExternalFeedCreateReleaseTriggerWatchesPackage is the control
// for the "never creates a release" warnings. The step is enabled, runs in every
// channel and still has both watched packages, so the trigger applies cleanly and
// the packages round-trip.
func TestAccOctopusDeployExternalFeedCreateReleaseTriggerWatchesPackage(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	prefix := "octopusdeploy_external_feed_create_release_trigger.test"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccExternalFeedCreateReleaseTriggerCheckDestroy(space),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccExternalFeedCreateReleaseTriggerExists(space, prefix),
					resource.TestCheckResourceAttr(prefix, "primary_package.#", "1"),
					resource.TestCheckResourceAttr(prefix, "package.#", "1"),
					resource.TestCheckResourceAttrSet(prefix, "primary_package.0.deployment_action_slug"),
					resource.TestCheckResourceAttrSet(prefix, "package.0.deployment_action_slug"),
					resource.TestCheckResourceAttr(prefix, "package.0.package_reference", "console.two"),
					resource.TestCheckResourceAttr(prefix, "is_disabled", "false"),
				),
				Config: testAccExternalFeedCreateReleaseTriggerWatchesPackageConfig(space.ID, false),
			},
		},
	})
}

// TestAccOctopusDeployExternalFeedCreateReleaseTriggerWatchesDisabledStep covers the
// case the guard warns about hardest: the watched step is disabled, so Octopus stores
// the trigger but never acts on it. The warning must not turn the apply into a
// failure, and the watched packages must still round-trip.
func TestAccOctopusDeployExternalFeedCreateReleaseTriggerWatchesDisabledStep(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	prefix := "octopusdeploy_external_feed_create_release_trigger.test"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccExternalFeedCreateReleaseTriggerCheckDestroy(space),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testAccExternalFeedCreateReleaseTriggerExists(space, prefix),
					resource.TestCheckResourceAttr(prefix, "primary_package.#", "1"),
					resource.TestCheckResourceAttr(prefix, "package.#", "1"),
					resource.TestCheckResourceAttr(prefix, "package.0.package_reference", "console.two"),
				),
				Config: testAccExternalFeedCreateReleaseTriggerWatchesPackageConfig(space.ID, true),
			},
		},
	})
}

// testAccExternalFeedCreateReleaseTriggerWatchesPackageConfig builds a project whose
// deployment process has one step with a primary package and one named package
// reference, and a trigger watching both. disabled marks the step disabled.
func testAccExternalFeedCreateReleaseTriggerWatchesPackageConfig(spaceID string, disabled bool) string {
	isDisabled := "false"
	if disabled {
		isDisabled = "true"
	}
	return providerSpaceConfig(spaceID) + `
data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_lifecycle" "test" {
  space_id = "` + spaceID + `"
  name     = "feed-trigger-lifecycle"
}

resource "octopusdeploy_project_group" "test" {
  space_id = "` + spaceID + `"
  name     = "feed-trigger-group"
}

resource "octopusdeploy_project" "test" {
  space_id         = "` + spaceID + `"
  name             = "feed-trigger-project"
  lifecycle_id     = octopusdeploy_lifecycle.test.id
  project_group_id = octopusdeploy_project_group.test.id
}

resource "octopusdeploy_channel" "test" {
  space_id   = "` + spaceID + `"
  name       = "feed-trigger-channel"
  project_id = octopusdeploy_project.test.id
}

resource "octopusdeploy_process" "test" {
  project_id = octopusdeploy_project.test.id
}

resource "octopusdeploy_process_step" "watched" {
  process_id  = octopusdeploy_process.test.id
  name        = "Watched step"
  slug        = "watched-step"
  type        = "Octopus.Script"
  is_disabled = ` + isDisabled + `

  execution_properties = {
    "Octopus.Action.RunOnServer"           = "True"
    "Octopus.Action.Script.ScriptSource"   = "Package"
    "Octopus.Action.Script.ScriptFileName" = "entry.sh"
  }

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
    }
  }
}

resource "octopusdeploy_external_feed_create_release_trigger" "test" {
  name       = "feed-trigger"
  space_id   = "` + spaceID + `"
  project_id = octopusdeploy_project.test.id
  channel_id = octopusdeploy_channel.test.id

  primary_package {
    deployment_action_slug = octopusdeploy_process_step.watched.slug
  }

  package {
    deployment_action_slug = octopusdeploy_process_step.watched.slug
    package_reference      = "console.two"
  }

  depends_on = [
    octopusdeploy_process_step.watched,
  ]
}
`
}
