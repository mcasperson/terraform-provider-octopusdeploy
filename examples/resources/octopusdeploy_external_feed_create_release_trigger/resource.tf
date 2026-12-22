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

data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example feed trigger group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example feed trigger project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_channel" "example" {
  name       = "Example feed trigger channel"
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

# A feed trigger watches packages of a deployment action, so the project needs a
# deployment process whose step consumes them. A step built from a package names
# one primary package - which a trigger watches without a package reference -
# and any number of referenced packages, which it watches by name. Such a step
# declares no script syntax, because the script comes from the package.
resource "octopusdeploy_process_step" "example" {
  process_id = octopusdeploy_process.example.id
  name       = "Run the shipped script"
  slug       = "run-the-shipped-script"
  type       = "Octopus.Script"

  execution_properties = {
    "Octopus.Action.Script.ScriptSource"   = "Package"
    "Octopus.Action.Script.ScriptFileName" = "entry.ps1"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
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
      properties = {
        "Extract" = "True"
      }
    }
  }
}

# A new version of either watched package creates a release in the channel.
resource "octopusdeploy_external_feed_create_release_trigger" "example" {
  name       = "Example feed trigger"
  space_id   = octopusdeploy_project.example.space_id
  project_id = octopusdeploy_project.example.id
  channel_id = octopusdeploy_channel.example.id

  primary_package {
    deployment_action_slug = octopusdeploy_process_step.example.slug
  }

  package {
    deployment_action_slug = octopusdeploy_process_step.example.slug
    package_reference      = "console.two"
  }

  depends_on = [
    octopusdeploy_process_step.example,
  ]
}
