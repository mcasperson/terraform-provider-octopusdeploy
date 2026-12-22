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

# A channel names the project it releases into. A project starts with a
# "Default" channel, which is the only channel needed when a project has a
# single release path.
resource "octopusdeploy_channel" "development" {
  name        = "Development Channel (OK to Delete)"
  description = "Releases of the 1.x line of the package step."
  project_id  = octopusdeploy_project.corporate_website.id

  # A rule narrows the releases that may travel through the channel. The version
  # range is a NuGet range, so this channel accepts the 1.x releases and nothing
  # later, and it is read as a rule of the step it names. A rule may also name a
  # `tag`, and `tenant_tags` on the channel restricts it to tagged tenants.
  rule {
    version_range = "[1.0.0,2.0.0)"

    action_package {
      deployment_action = octopusdeploy_process_step.package_step.name
    }
  }

  depends_on = [octopusdeploy_process_step.package_step]
}

# Git reference rules - `git_reference_rules` and `git_resource_rules` - are only
# accepted on a channel of a version controlled project, which Octopus creates
# once the project is pointed at a Git repository, so they are not shown here.
