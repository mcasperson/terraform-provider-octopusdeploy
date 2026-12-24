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

# A channel belongs to a project, and its rules refer to a step in that project's
# deployment process, so the fixtures below create all of them.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "websites" {
  name = "Websites"
}

resource "octopusdeploy_project" "corporate_website" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Corporate website"
  project_group_id = octopusdeploy_project_group.websites.id
}

data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_process" "corporate_website" {
  project_id = octopusdeploy_project.corporate_website.id
}

resource "octopusdeploy_process_step" "package_step" {
  process_id = octopusdeploy_process.corporate_website.id
  name       = "Package deployment"
  type       = "Octopus.TentaclePackage"

  properties = {
    "Octopus.Action.TargetRoles" = "Webserver"
  }

  primary_package = {
    feed_id    = data.octopusdeploy_feeds.built_in.feeds[0].id
    package_id = "MyPackage"
  }
}

resource "octopusdeploy_channel" "development" {
  name       = "Development channel"
  project_id = octopusdeploy_project.corporate_website.id

  rule {
    version_range = "[1.0.0,2.0.0)"

    action_package {
      deployment_action = octopusdeploy_process_step.package_step.name
    }
  }

  depends_on = [octopusdeploy_process_step.package_step]
}

resource "octopusdeploy_channel" "beta" {
  name       = "Beta channel"
  project_id = octopusdeploy_project.corporate_website.id

  rule {
    version_range = "[2.0.0,3.0.0)"

    action_package {
      deployment_action = octopusdeploy_process_step.package_step.name
    }
  }

  depends_on = [octopusdeploy_process_step.package_step]
}

# Reads the channels of one project. `project_id` limits the read to that project,
# `ids` and `partial_name` narrow the result, and `skip` and `take` page it. The
# channels are read at apply time, so `depends_on` makes sure the read happens
# after the channels exist.
data "octopusdeploy_channels" "example" {
  project_id   = octopusdeploy_project.corporate_website.id
  ids          = [octopusdeploy_channel.development.id, octopusdeploy_channel.beta.id]
  partial_name = "channel"
  skip         = 0
  take         = 100

  depends_on = [
    octopusdeploy_channel.development,
    octopusdeploy_channel.beta,
  ]
}

output "channel_names" {
  value = [for channel in data.octopusdeploy_channels.example.channels : channel.name]
}
