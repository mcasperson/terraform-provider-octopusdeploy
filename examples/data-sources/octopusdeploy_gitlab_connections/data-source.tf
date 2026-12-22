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

# The GitLab connections that the space Spaces-1 can use.
data "octopusdeploy_gitlab_connections" "space" {
  space_id = "Spaces-1"
}

output "gitlab_connection_names" {
  value = data.octopusdeploy_gitlab_connections.space.gitlab_connections[*].display_name
}
