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
  description           = "A space for the development team."
  name                  = "Dev Team Space"
  is_default            = false
  is_task_queue_stopped = true

  # Users-1 is the built-in administrator and teams-managers is a built-in system team.
  space_managers_team_members = ["Users-1"]
  space_managers_teams        = ["teams-managers"]
}