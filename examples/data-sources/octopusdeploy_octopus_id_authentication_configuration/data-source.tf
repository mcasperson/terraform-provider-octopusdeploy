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

data "octopusdeploy_octopus_id_authentication_configuration" "example" {}

output "octopus_id_authentication_configuration" {
  value = data.octopusdeploy_octopus_id_authentication_configuration.example
}
