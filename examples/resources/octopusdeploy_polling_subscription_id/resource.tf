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

resource "octopusdeploy_polling_subscription_id" "example" {}

resource "octopusdeploy_polling_subscription_id" "example_with_dependencies" {
  dependencies = {
    environment_id = octopusdeploy_environment.example.id
  }
}

# Use example_with_dependencies.polling_uri as the URI of a polling tentacle
# deployment target.