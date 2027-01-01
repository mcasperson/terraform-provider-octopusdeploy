package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDataSourceBuiltInTriggers(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	dataSource := fmt.Sprintf("data.octopusdeploy_built_in_triggers.%s_all", resourceID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// A project configured to create a release from a package reports that
			// configuration as one built-in trigger, identified by the project it
			// belongs to because the strategy Octopus stores has no identity of its
			// own.
			{
				Config: testAccBuiltInTriggerFixtures(resourceID) + testAccDataSourceBuiltInTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(dataSource),
					resource.TestCheckResourceAttr(dataSource, "built_in_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(dataSource, "built_in_triggers.0.id", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "built_in_triggers.0.project_id", "octopusdeploy_project."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "built_in_triggers.0.channel_id", "octopusdeploy_channel."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSource, "built_in_triggers.0.release_creation_package.deployment_action", resourceID+" step"),
					resource.TestCheckResourceAttr(dataSource, "built_in_triggers.0.release_creation_package.package_reference", "console.one"),
				),
			},
			// The ids filter applies to that project id, and a project that is not
			// configured this way reports nothing.
			{
				Config: testAccBuiltInTriggerFixtures(resourceID) + testAccDataSourceBuiltInTriggersByIDConfig(resourceID) +
					testAccDataSourceBuiltInTriggersInOtherProjectConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_built_in_triggers.%[1]s_id", resourceID), "built_in_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_built_in_triggers.%[1]s_id", resourceID), "built_in_triggers.0.id", "octopusdeploy_project."+resourceID, "id"),
					testAccCheckDataSourceIDSet(fmt.Sprintf("data.octopusdeploy_built_in_triggers.%[1]s_other", resourceID)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_built_in_triggers.%[1]s_other", resourceID), "built_in_triggers.#", "0"),
				),
			},
		},
	})
}

// testAccBuiltInTriggerFixtures creates a project whose release creation is driven
// by a package of a deployment step - which is what a built-in trigger is - plus a
// second project that has no release creation strategy at all.
func testAccBuiltInTriggerFixtures(resourceID string) string {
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
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host hello"
  }

  packages = {
    "console.one" = {
      package_id           = "console.one"
      feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
      acquisition_location = "Server"
      properties = {
        "Extract" = "True"
      }
    }
  }
}

resource "octopusdeploy_built_in_trigger" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  channel_id = octopusdeploy_channel.%[1]s.id

  release_creation_package = {
    deployment_action = "%[1]s step"
    package_reference = "console.one"
  }

  depends_on = [
    octopusdeploy_process_step.%[1]s,
  ]
}
`, resourceID)
}

func testAccDataSourceBuiltInTriggersConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_built_in_triggers" "%[1]s_all" {
  project_id = octopusdeploy_project.%[1]s.id

  depends_on = [
    octopusdeploy_built_in_trigger.%[1]s,
  ]
}
`, resourceID)
}

func testAccDataSourceBuiltInTriggersByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_built_in_triggers" "%[1]s_id" {
  project_id = octopusdeploy_project.%[1]s.id
  ids        = [octopusdeploy_project.%[1]s.id]
}
`, resourceID)
}

func testAccDataSourceBuiltInTriggersInOtherProjectConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_built_in_triggers" "%[1]s_other" {
  project_id = octopusdeploy_project.%[1]s_other.id
}
`, resourceID)
}
