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

# An empty `partial_name` matches every team, paged with `skip` and `take`.
# `spaces` limits the result to teams that belong to the listed spaces, and
# `include_system` adds the teams that belong to no space, such as Everyone,
# Octopus Administrators and Octopus Managers. Without `spaces`, only the
# system teams are returned. Narrow the result further with `partial_name` or `ids`.
data "octopusdeploy_teams" "example" {
  include_system = true
  partial_name   = ""
  spaces         = ["Spaces-1"]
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
