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
  name                        = "Documentation Spaces Example"
  slug                        = "documentation-spaces-example"
  description                 = "Space used by the octopusdeploy_spaces data source example."
  is_task_queue_stopped       = true
  space_managers_teams        = ["teams-managers"]
  space_managers_team_members = ["Users-1"]
}

data "octopusdeploy_spaces" "spaces" {
  ids  = [octopusdeploy_space.example.id]
  skip = 0
  take = 100
}

output "example_space_id" {
  value = data.octopusdeploy_spaces.spaces.spaces[0].id
}
