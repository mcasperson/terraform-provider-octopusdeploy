package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccProjectAutoCreateReleaseChannelUpdate moves the release creation channel to a second
// channel and back. The update must keep the resource ID stable, which Terraform checks because
// the ID is computed and unknown in an update plan.
func TestAccProjectAutoCreateReleaseChannelUpdate(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	prefix := fmt.Sprintf("octopusdeploy_project_auto_create_release.%s", localName)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: configTestAccProjectAutoCreateReleaseChannel(localName, "default"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(prefix, "id"),
					resource.TestCheckResourceAttrSet(prefix, "release_creation_package_step_id"),
					resource.TestCheckResourceAttr(prefix, "release_creation_package.0.package_reference", "MyApp"),
				),
			},
			{
				Config: configTestAccProjectAutoCreateReleaseChannel(localName, "second"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(prefix, "id"),
					resource.TestCheckResourceAttrPair(prefix, "channel_id", fmt.Sprintf("octopusdeploy_channel.%s_second", localName), "id"),
				),
			},
			{
				Config: configTestAccProjectAutoCreateReleaseChannel(localName, "default"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(prefix, "id"),
					resource.TestCheckResourceAttrPair(prefix, "channel_id", fmt.Sprintf("octopusdeploy_channel.%s_default", localName), "id"),
				),
			},
		},
	})
}

// configTestAccProjectAutoCreateReleaseChannel builds a project with a watched package step and
// two channels. channelKey ("default" or "second") selects which channel receives the releases.
func configTestAccProjectAutoCreateReleaseChannel(localName string, channelKey string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_project_group" "%[1]s" {
  name = "%[1]s group"
}

resource "octopusdeploy_lifecycle" "%[1]s" {
  name = "%[1]s lifecycle"
}

resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s env"
}

resource "octopusdeploy_project" "%[1]s" {
  name             = "%[1]s project"
  lifecycle_id     = octopusdeploy_lifecycle.%[1]s.id
  project_group_id = octopusdeploy_project_group.%[1]s.id
}

data "octopusdeploy_feeds" "%[1]s" {
  feed_type = "BuiltIn"
  take      = 1
}

resource "octopusdeploy_channel" "%[1]s_default" {
  name         = "%[1]s default channel"
  lifecycle_id = octopusdeploy_lifecycle.%[1]s.id
  project_id   = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_channel" "%[1]s_second" {
  name         = "%[1]s second channel"
  lifecycle_id = octopusdeploy_lifecycle.%[1]s.id
  project_id   = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process_step" "%[1]s" {
  process_id   = octopusdeploy_process.%[1]s.id
  name         = "Deploy Package Action"
  type         = "Octopus.Script"
  condition    = "Success"
  environments = [octopusdeploy_environment.%[1]s.id]

  execution_properties = {
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host \"Deploying MyApp\""
  }

  packages = {
    "MyApp" = {
      package_id           = "MyApp"
      acquisition_location = "Server"
      feed_id              = data.octopusdeploy_feeds.%[1]s.feeds[0].id
    }
  }
}

resource "octopusdeploy_project_auto_create_release" "%[1]s" {
  deployment_process_id = octopusdeploy_process.%[1]s.id
  channel_id            = octopusdeploy_channel.%[1]s_%[2]s.id

  release_creation_package {
    deployment_action = octopusdeploy_process_step.%[1]s.name
    package_reference = "MyApp"
  }
}
`, localName, channelKey)
}
