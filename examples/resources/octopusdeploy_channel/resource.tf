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

# A channel belongs to a project, so the project has to exist first. Every space
# has a "Default Lifecycle", which this project reuses.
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

# A version rule restricts the releases of one package that may travel through
# the channel, so the project needs a step that consumes a package.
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

# Every project starts with a "Default" channel. The name of a channel must be
# unique in the project.
resource "octopusdeploy_channel" "development" {
  name        = "Development Channel (OK to Delete)"
  description = "Releases of the 1.x line of the package step."
  project_id  = octopusdeploy_project.corporate_website.id

  # Only versions from 1.0.0 up to 2.0.0 can go through this channel. The range
  # alone also allows 2.0.0-beta, because a pre-release comes before its release.
  # The tag is a regular expression for the pre-release part, so "^$" allows only
  # versions without one.
  rule {
    version_range = "[1.0.0,2.0.0)"
    tag           = "^$"

    # A step with several `packages` also needs a `package_reference`, the name
    # of the package. Leave it out for the primary package.
    action_package {
      deployment_action = octopusdeploy_process_step.package_step.name
    }
  }

  # `is_default = true` makes this the default channel instead of the one that
  # was. Set it for only one channel of a project. Leave it out to keep what
  # Octopus holds.

  # Octopus refuses a rule for a step that does not exist.
  depends_on = [octopusdeploy_process_step.package_step]
}

# `git_reference_rules` and `git_resource_rules` need a version controlled
# project. Their patterns are compared with the full name of a reference, such as
# "refs/heads/main". `type = "EphemeralEnvironment"` needs a parent environment,
# which this provider can read (`octopusdeploy_parent_environments`) but not
# create.
