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

resource "octopusdeploy_team" "example" {
  description = "Approves deployments to the production environment."
  name        = "Release approvers"

  # User IDs, which can be looked up with the octopusdeploy_users data source.
  # Users-1 is the built-in administrator.
  users = ["Users-1"]
}
