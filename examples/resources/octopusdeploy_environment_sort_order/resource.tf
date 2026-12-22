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

# Show production-like environments first. Environments not listed keep their
# current relative order after the listed ones.
resource "octopusdeploy_environment" "development" {
  name = "Development"
}

resource "octopusdeploy_environment" "test" {
  name = "Test"
}

resource "octopusdeploy_environment" "production" {
  name = "Production"
}

resource "octopusdeploy_environment_sort_order" "default" {
  environment_ids = [
    octopusdeploy_environment.production.id,
    octopusdeploy_environment.test.id,
    octopusdeploy_environment.development.id,
  ]
}
