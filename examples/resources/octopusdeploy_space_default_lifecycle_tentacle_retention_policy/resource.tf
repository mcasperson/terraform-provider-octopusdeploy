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
  is_default            = false
  is_task_queue_stopped = true
  name                  = "Dev Team Space"
  space_managers_teams  = ["teams-administrators"]
}

# A space already has a default retention policy, so this resource updates that
# policy rather than creating a new one.
resource "octopusdeploy_space_default_lifecycle_tentacle_retention_policy" "example" {
  quantity_to_keep = 10
  space_id         = octopusdeploy_space.example.id
  strategy         = "Count"
  unit             = "Items"
}
