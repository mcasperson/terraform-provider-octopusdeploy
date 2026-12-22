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

# The space is looked up by name: the read searches spaces by name and matches
# the one named here case-insensitively, so naming a space is what finds it. Use
# the name of the space you want, not its ID.
data "octopusdeploy_space" "example" {
  name = "Default"
}

output "space" {
  value = {
    id                    = data.octopusdeploy_space.example.id
    name                  = data.octopusdeploy_space.example.name
    slug                  = data.octopusdeploy_space.example.slug
    description           = data.octopusdeploy_space.example.description
    is_default            = data.octopusdeploy_space.example.is_default
    is_task_queue_stopped = data.octopusdeploy_space.example.is_task_queue_stopped
    space_managers_teams  = data.octopusdeploy_space.example.space_managers_teams
  }
}
