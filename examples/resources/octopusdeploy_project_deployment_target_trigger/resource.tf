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

resource "octopusdeploy_lifecycle" "example" {
  name = "Example lifecycle"
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

resource "octopusdeploy_project" "example" {
  name             = "Example project"
  lifecycle_id     = octopusdeploy_lifecycle.example.id
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

# Deploys the project to a target that becomes unhealthy in the environment.
resource "octopusdeploy_project_deployment_target_trigger" "example" {
  name             = "Example deployment target trigger"
  project_id       = octopusdeploy_project.example.id
  event_categories = ["MachineUnhealthy"]
  roles            = ["web-server"]
  environment_ids  = [octopusdeploy_environment.example.id]
}
