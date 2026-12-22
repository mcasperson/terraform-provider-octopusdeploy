terraform {
  required_providers {
    octopusdeploy = {
      source  = "mcasperson/octopusdeploy"
      version = "~> 2.0"
    }
  }
}

provider "octopusdeploy" {
  address  = "https://instance.octopus.app"
  api_key  = "API-APIKEYGOESHERE"
  space_id = "Spaces-1"
}

data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

# A built-in trigger watches a package from the Octopus Server built-in feed.
# Octopus refuses a package acquired from any other feed, so that is the feed
# the step below has to consume it from.
data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example built-in trigger group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example built-in trigger project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_channel" "example" {
  name       = "Example built-in trigger channel"
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

# A built-in trigger is the project's Automatic Release Creation setting: it
# creates a release when a new version of a package the deployment process
# consumes appears, so the watched package has to belong to a step of the
# process, and that step has to stay enabled - Octopus refuses to disable a
# step a trigger is watching.
resource "octopusdeploy_process_step" "example" {
  process_id = octopusdeploy_process.example.id
  name       = "Deploy the console app"
  slug       = "deploy-the-console-app"
  type       = "Octopus.Script"

  execution_properties = {
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host hello"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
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

# `deployment_action` names the step and `package_reference` names the package
# of that step whose new versions start a release. The step has to be named
# exactly - Octopus matches the step name or its action ID, and refuses a step
# slug - and the package reference is the key of its entry in the step above.
#
# Leave `release_creation_package_step_id` out: Octopus works it out for itself
# and answers the ID of the step's action, which is not the ID
# octopusdeploy_process_step reports, so setting it fails the apply.
#
# The trigger is a setting of the project, so a project has only one. Keep
# octopusdeploy_project_auto_create_release and the deprecated
# octopusdeploy_project.release_creation_strategy block away from a project this
# resource manages, because they all write the same setting.
resource "octopusdeploy_built_in_trigger" "example" {
  project_id = octopusdeploy_project.example.id
  channel_id = octopusdeploy_channel.example.id

  release_creation_package = {
    deployment_action = octopusdeploy_process_step.example.name
    package_reference = "console.one"
  }

  # Needed when deployment_action is written as a literal rather than read from
  # the step, because that is what orders the step before the trigger.
  depends_on = [
    octopusdeploy_process_step.example,
  ]
}
