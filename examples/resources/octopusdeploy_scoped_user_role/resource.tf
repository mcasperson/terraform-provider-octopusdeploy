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

# Built-in and custom roles can be looked up with this data source.
data "octopusdeploy_user_roles" "project_viewer" {
  partial_name = "Project viewer"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_team" "example" {
  description = "Can see everything about the projects in the example environment."
  name        = "Project viewers"

  # Users-1 is the built-in administrator.
  users = ["Users-1"]
}

# This role is scoped to one environment; omit the _ids attributes to apply the
# role to every environment in the space. Project viewer is a space-level role,
# which Octopus refuses at the system level, so space_id must name the space the
# provider is configured with.
resource "octopusdeploy_scoped_user_role" "example" {
  environment_ids = [octopusdeploy_environment.example.id]
  space_id        = "Spaces-1"
  team_id         = octopusdeploy_team.example.id
  user_role_id    = data.octopusdeploy_user_roles.project_viewer.user_roles[0].id
}
