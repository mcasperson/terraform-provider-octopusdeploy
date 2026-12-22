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

data "octopusdeploy_authorization_server_configuration" "example" {}

output "authorization_server_configuration" {
  value = data.octopusdeploy_authorization_server_configuration.example
}
