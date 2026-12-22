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

# An empty `partial_name` matches every team, so this lists what the space
# holds, paged with `skip` and `take`. Teams that exist in every space - the
# built-in Administrators and Guests teams - are included by `include_system`.
# Narrow the result with `partial_name`, `ids` or `spaces`.
data "octopusdeploy_teams" "example" {
  include_system = true
  partial_name   = ""
  skip           = 0
  take           = 10
}

output "teams" {
  value = [
    for team in data.octopusdeploy_teams.example.teams : {
      id               = team.id
      name             = team.name
      space_id         = team.space_id
      users            = team.users
      can_be_deleted   = team.can_be_deleted
      can_change_roles = team.can_change_roles
    }
  ]
}
