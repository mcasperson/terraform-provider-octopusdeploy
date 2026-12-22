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

data "octopusdeploy_platform_hub_github_connections" "all" {
}

output "platform_hub_github_connection_ids" {
  value = data.octopusdeploy_platform_hub_github_connections.all.github_connections[*].id
}
