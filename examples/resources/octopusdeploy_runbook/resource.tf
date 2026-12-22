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

# Every Octopus Deploy instance has a Default lifecycle.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_runbook" "example" {
  description       = "Restarts the service that hosts the application."
  environment_scope = "Specified"
  environments      = [octopusdeploy_environment.example.id]
  name              = "Restart service"
  project_id        = octopusdeploy_project.example.id

  retention_policy_with_strategy {
    quantity_to_keep = 10
    strategy         = "Count"
    unit             = "Items"
  }
}
