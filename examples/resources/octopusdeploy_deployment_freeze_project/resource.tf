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

# The freeze itself covers a window of time; the scope resources below decide
# which projects and environments it covers. Octopus rejects a freeze whose end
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

# A project scope freezes one project, and the environments it lists are the
# environments the freeze covers. A scope that names no environments covers every
# environment of the project.
resource "octopusdeploy_deployment_freeze_project" "online_store_freeze" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.change_freeze.id
  project_id          = octopusdeploy_project.online_store.id
  environment_ids = [
    octopusdeploy_environment.apac.id,
    octopusdeploy_environment.emea.id,
  ]
}
