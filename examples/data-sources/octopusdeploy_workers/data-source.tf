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

data "octopusdeploy_workers" "example" {
  communication_styles  = ["TentaclePassive"]
  health_statuses       = ["Unavailable"]
  ids                   = ["Workers-123"]
  name                  = "Exact name"
  partial_name          = "Test"
  skip                  = 5
  take                  = 100
  is_disabled           = true
}