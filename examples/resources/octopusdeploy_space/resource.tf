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

resource "octopusdeploy_space" "example" {
  description                 = "A space for the development team."
  name                        = "Dev Team Space"
  is_default                  = false
  is_task_queue_stopped       = false
  space_managers_team_members = ["Users-123", "Users-321"]
  space_managers_teams        = ["teams-everyone"]
}