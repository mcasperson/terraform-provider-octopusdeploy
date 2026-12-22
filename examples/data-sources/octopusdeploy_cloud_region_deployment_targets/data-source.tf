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

data "octopusdeploy_cloud_region_deployment_targets" "example" {
  environments = ["Environments-123", "Environments-321"]
  ids          = ["Machines-123"]
  name         = "Azure North America"
  partial_name = "Azure Nor"
  skip         = 5
  take         = 100
}
