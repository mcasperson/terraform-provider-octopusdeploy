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

resource "octopusdeploy_environment" "cloud_region_example" {
  name        = "Cloud region target environment (OK to delete)"
  description = "Environment used by the cloud region deployment target example"
}

resource "octopusdeploy_static_worker_pool" "cloud_region_example" {
  name        = "Cloud region target worker pool (OK to delete)"
  description = "Worker pool that runs steps against the cloud region deployment target"
}

resource "octopusdeploy_cloud_region_deployment_target" "example" {
  default_worker_pool_id = octopusdeploy_static_worker_pool.cloud_region_example.id
  environments           = [octopusdeploy_environment.cloud_region_example.id]
  name                   = "Cloud Region Deployment Target (OK to Delete)"
  roles                  = ["Development Team", "System Administrators"]

  tenanted_deployment_participation = "Untenanted"
}
