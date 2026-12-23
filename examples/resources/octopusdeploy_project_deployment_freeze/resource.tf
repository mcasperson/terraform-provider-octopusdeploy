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

# Every space has a "Default Lifecycle", which the project below uses.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "retail" {
  name = "Retail (OK to Delete)"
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

# The freeze belongs to the project named by owner_id, and covers the window from
# start to end on each environment in environment_ids. The end date must be in
# the future. Always set environment_ids with at least one environment: Octopus
# accepts a freeze without it, but this provider then fails the apply with an
# inconsistent result. Octopus keeps the environments in the order they are
# written, so reordering them is an update in place. The resource cannot be
# imported.
resource "octopusdeploy_project_deployment_freeze" "online_store_freeze" {
  owner_id = octopusdeploy_project.online_store.id
  name     = "Online store change freeze (OK to Delete)"
  start    = "2030-06-30T00:00:00+10:00"
  end      = "2030-07-02T00:00:00+10:00"
  environment_ids = [
    octopusdeploy_environment.apac.id,
    octopusdeploy_environment.emea.id,
  ]
}
