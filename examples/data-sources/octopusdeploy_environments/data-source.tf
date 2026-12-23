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

resource "octopusdeploy_environment" "development" {
  name        = "Example environments data source development"
  description = "Environment created by the environments data source example."
}

resource "octopusdeploy_environment" "production" {
  name        = "Example environments data source production"
  description = "Environment created by the environments data source example."
}

data "octopusdeploy_environments" "example" {
  ids  = [octopusdeploy_environment.development.id, octopusdeploy_environment.production.id]
  skip = 0
  take = 100

  # Wait for both fixtures so the read does not happen before they exist.
  depends_on = [
    octopusdeploy_environment.development,
    octopusdeploy_environment.production,
  ]
}

output "environments" {
  value = [
    for environment in data.octopusdeploy_environments.example.environments : {
      id   = environment.id
      name = environment.name
    }
  ]
}
