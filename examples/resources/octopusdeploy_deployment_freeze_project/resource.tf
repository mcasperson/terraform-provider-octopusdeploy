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

# The freeze itself covers a window of time; the scope resource below decides
# which project and environments it covers. Octopus rejects a freeze whose end
# date has already passed, so the window is written in the future.
resource "octopusdeploy_deployment_freeze" "change_freeze" {
  name  = "Change freeze (OK to Delete)"
  start = "2030-06-30T00:00:00+10:00"
  end   = "2030-07-02T00:00:00+10:00"
}

# A scope names real entities, so the project and the environments it covers
# have to exist. Every space has a "Default Lifecycle", reused here.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "retail" {
  name = "Retail"
}

resource "octopusdeploy_environment" "apac" {
  name = "APAC (OK to Delete)"
}

resource "octopusdeploy_environment" "emea" {
  name = "EMEA (OK to Delete)"
}

resource "octopusdeploy_project" "online_store" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Online store (OK to Delete)"
  project_group_id = octopusdeploy_project_group.retail.id
}

# A scope entry freezes one project, and environment_ids are the environments it
# is frozen on. At least one environment is required: Octopus refuses a scope
# entry that names none, and only a freeze holding no scope at all covers the
# whole space. Octopus keeps these entries inside the freeze as a map of project
# id to environment ids, so use one resource per project - two entries naming the
# same freeze and project overwrite each other, and destroying either removes the
# scope for both. The id Terraform reports is the pair joined with a colon, e.g.
# "DeploymentFreezes-1:Projects-2"; the resource cannot be imported.
resource "octopusdeploy_deployment_freeze_project" "online_store_freeze" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.change_freeze.id
  project_id          = octopusdeploy_project.online_store.id
  environment_ids = [
    octopusdeploy_environment.apac.id,
    octopusdeploy_environment.emea.id,
  ]
}
