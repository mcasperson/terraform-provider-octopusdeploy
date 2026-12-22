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

# Every GitHub connection of the space the provider is configured with.
data "octopusdeploy_github_connections" "all" {
}

output "github_installation_accounts" {
  value = [for connection in data.octopusdeploy_github_connections.all.github_connections : connection.account_login]
}
