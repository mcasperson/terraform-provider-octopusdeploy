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

resource "octopusdeploy_cloud_region_deployment_target" "example" {
  default_worker_pool_id = "WorkerPools-123"
  environments           = ["Environments-123", "Environment-321"]
  name                   = "Azure Web App Deployment Target (OK to Delete)"
  roles                  = ["Development Team", "System Administrators"]
}
