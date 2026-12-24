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

resource "octopusdeploy_environment" "cloud_region_data_source_example" {
  name        = "Cloud region DS environment (OK to delete)"
  description = "Environment used by the cloud region deployment targets data source example"
}

# The worker pool runs the steps that a cloud region target stands for, so it
# is what the target is given as its default worker pool.
resource "octopusdeploy_static_worker_pool" "cloud_region_data_source_example" {
  name        = "Cloud region DS worker pool (OK to delete)"
  description = "Worker pool used by the cloud region deployment targets data source example"
}

# The target is created so the data source has a record to return. Its ID is
# used as a filter, which also makes the data source wait for the target.
# Octopus stores a cloud region target with communication style "None", and the
# data source only ever returns targets with that style, so every match here is
# a cloud region target.
resource "octopusdeploy_cloud_region_deployment_target" "cloud_region_data_source_example" {
  default_worker_pool_id            = octopusdeploy_static_worker_pool.cloud_region_data_source_example.id
  environments                      = [octopusdeploy_environment.cloud_region_data_source_example.id]
  name                              = "Cloud Region Data Source Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
}

data "octopusdeploy_cloud_region_deployment_targets" "example" {
  environments = [octopusdeploy_environment.cloud_region_data_source_example.id]
  ids          = [octopusdeploy_cloud_region_deployment_target.cloud_region_data_source_example.id]
  partial_name = "Data Source Target"
  skip         = 0
  take         = 100
}

output "cloud_region_deployment_target_names" {
  description = "The names of the cloud region deployment targets that match the filter"
  value       = [for target in data.octopusdeploy_cloud_region_deployment_targets.example.cloud_region_deployment_targets : target.name]
}
