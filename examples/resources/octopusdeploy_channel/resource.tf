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
# single release path. A channel name must be unique within the project, may not
# be "all", and is limited to 200 characters.
resource "octopusdeploy_channel" "development" {
  name        = "Development Channel (OK to Delete)"
  description = "Releases of the 1.x line of the package step."
  project_id  = octopusdeploy_project.corporate_website.id

  # A rule narrows the releases that may travel through the channel. The version
  # range is a NuGet range, so this channel accepts the 1.x releases and nothing
  # later, and it is read as a rule of the step it names. A rule may instead name
  # a `tag`, but every rule needs one of the two, and the step it names must
  # exist in the project's deployment process. `tenant_tags` on the channel
  # restricts it to tagged tenants and must name tags the space already has.
  rule {
    version_range = "[1.0.0,2.0.0)"

    action_package {
      deployment_action = octopusdeploy_process_step.package_step.name
    }
  }

  # `package_reference` only means anything on a step that has named package
  # references - a step of type `Octopus.Script` given several `packages`. A step
  # of type `Octopus.TentaclePackage` has one unnamed package, and Octopus
  # answers any reference named for it as null, which fails the apply, so it is
  # left out here.
  #
  # `is_default = true` makes this the project's default channel and demotes
  # whichever channel of the project held the flag. Octopus refuses to delete a
  # channel while it holds that flag, so such a configuration cannot be destroyed
  # until another channel of the same project has been made the default.

  depends_on = [octopusdeploy_process_step.package_step]
}

# Git reference rules - `git_reference_rules` and `git_resource_rules` - are only
# accepted on a channel of a version controlled project, which Octopus creates
# once the project is pointed at a Git repository, so they are not shown here.
# `type = "EphemeralEnvironment"` needs a `parent_environment_id`, and this
# provider can read a parent environment (`octopusdeploy_parent_environments`)
# but not create one, so that type is not shown either.
