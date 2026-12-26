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

# The trigger watches a package of this step. Octopus creates no releases while
# the step is disabled.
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

# This is the Automatic Release Creation setting of the project, so a project has
# only one. Do not use it together with `auto_create_release` or
# `release_creation_strategy` of octopusdeploy_project, or with
# octopusdeploy_project_auto_create_release, because they write the same setting.
#
# Octopus refuses to delete the step or the channel of a trigger. To move the
# trigger to another one and remove the old one in the same apply, first apply
# `lifecycle { create_before_destroy = true }` on the step or the channel.
resource "octopusdeploy_built_in_trigger" "example" {
  project_id = octopusdeploy_project.example.id
  channel_id = octopusdeploy_channel.example.id

  release_creation_package = {
    # The name of the step, not its slug. Reading it from the step also makes
    # Terraform create the step first.
    deployment_action = octopusdeploy_process_step.example.name
    # The key in `packages` of the step, not the ID of the package.
    package_reference = "console.one"
  }
}
