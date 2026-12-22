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

data "octopusdeploy_azure_service_fabric_cluster_deployment_targets" "example" {
  health_statuses = ["Healthy", "Unavailable"]
  ids             = ["Machines-123", "Machines-321"]
  partial_name    = "Defau"
  skip            = 5
  take            = 100
}
