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

resource "octopusdeploy_project_deployment_target_trigger" "example" {
  name             = "[deployment_target_trigger_name]"
  project_id       = "Projects-123"
  event_categories = ["MachineUnhealthy"]
}