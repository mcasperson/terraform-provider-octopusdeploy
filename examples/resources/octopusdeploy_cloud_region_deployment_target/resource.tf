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

# Steps for the target run on a worker of this pool. The pool needs a worker before
# a deployment can use it. Octopus does not delete a pool that a target uses, and
# Terraform deletes a pool before it updates the target. To remove or change the
# pool, first apply the target without the old one, and then delete the old one in
# an apply of its own.
resource "octopusdeploy_static_worker_pool" "cloud_region_example" {
  name        = "Cloud region target worker pool (OK to delete)"
  description = "Worker pool that runs steps against the cloud region deployment target"
}

resource "octopusdeploy_machine_policy" "cloud_region_example" {
  name = "Cloud region target machine policy (OK to delete)"
}

resource "octopusdeploy_cloud_region_deployment_target" "example" {
  # Without a worker pool, steps run on the default worker pool of the space, which
  # is the Octopus Server itself when that pool has no workers.
  default_worker_pool_id            = octopusdeploy_static_worker_pool.cloud_region_example.id
  environments                      = [octopusdeploy_environment.cloud_region_example.id]
  machine_policy_id                 = octopusdeploy_machine_policy.cloud_region_example.id
  name                              = "Cloud Region Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
}
