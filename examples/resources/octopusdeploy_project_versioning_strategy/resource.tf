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

resource "octopusdeploy_project_group" "tp" {
  name        = "DevOps Projects"
  description = "My DevOps projects group"
}

resource "octopusdeploy_project" "tp" {
  name             = "My DevOps Project"
  description      = "test project"
  lifecycle_id     = "Lifecycles-1"
  project_group_id = octopusdeploy_project_group.tp.id

  depends_on = [octopusdeploy_project_group.tp]
}

resource "octopusdeploy_process" "process" {
  project_id = octopusdeploy_project.tp.id

  depends_on = [octopusdeploy_project.tp]
}

resource "octopusdeploy_process_step" "hello_world" {
  process_id = octopusdeploy_process.process.id
  name       = "Hello World"
  type       = "Octopus.Script"

  properties = {
    "Octopus.Action.TargetRoles" = "hello-world"
  }

  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host 'hello world'"
  }

  packages = {
    "Package" = {
      feed_id              = "feeds-builtin"
      package_id           = "myExpressApp"
      acquisition_location = "Server"
    }
  }
}

######
# NOTE: A project has one versioning strategy, and each resource writes the whole strategy. Use either
# template or donor_package for a given project, and never two versioning strategy resources on one project.
######
resource "octopusdeploy_project_versioning_strategy" "using_template" {
  project_id = octopusdeploy_project.tp.id
  space_id   = octopusdeploy_project.tp.space_id
  # See https://octopus.com/docs/releases/release-versioning for variable syntax
  template = "#{Octopus.Version.LastMajor}.#{Octopus.Version.NextMinor}-alpha"
  depends_on = [
    octopusdeploy_project_group.tp,
    octopusdeploy_process_step.hello_world
  ]
}

# To take the version from a package instead, give that project its own versioning strategy with
# donor_package in place of template. deployment_action names a step of that project, and
# package_reference names one of the step's packages:
#
# resource "octopusdeploy_project_versioning_strategy" "using_donor_package" {
#   project_id = octopusdeploy_project.other.id
#   donor_package = {
#     deployment_action = "Hello World"
#     package_reference = "Package"
#   }
# }
