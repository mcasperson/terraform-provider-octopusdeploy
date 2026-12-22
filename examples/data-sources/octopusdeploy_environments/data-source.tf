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

data "octopusdeploy_environments" "example" {
  ids          = ["Environments-123", "Environments-321"]
  name         = "Production"
  partial_name = "Produc"
  skip         = 5
  take         = 100
}
