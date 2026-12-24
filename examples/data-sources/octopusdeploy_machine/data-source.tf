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

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_listening_tentacle_deployment_target" "example" {
  environments                      = [octopusdeploy_environment.example.id]
  name                              = "Example listening tentacle target"
  roles                             = ["web"]
  tenanted_deployment_participation = "Untenanted"
  tentacle_url                      = "https://localhost:10933/"
  thumbprint                        = "4E8FF0D8E2A54E5C7B0E9C0D6A2B1F3C4D5E6F70"
}

# Deprecated in favour of the machine-type data sources above, but it reads any
# machine - target, worker or subscription - by its exact name.
data "octopusdeploy_machine" "example" {
  name = octopusdeploy_listening_tentacle_deployment_target.example.name
}
