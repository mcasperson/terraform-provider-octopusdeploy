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

# An empty `partial_name` matches every pool, so this lists what the space
# holds, paged with `skip` and `take`. Every space has a default pool, so the
# read answers even before any pool has been created. Narrow the result with
# `name`, `partial_name` or `ids`.
data "octopusdeploy_worker_pools" "example" {
  partial_name = ""
  skip         = 0
  take         = 10
}

output "worker_pools" {
  value = [
    for pool in data.octopusdeploy_worker_pools.example.worker_pools : {
      id               = pool.id
      name             = pool.name
      is_default       = pool.is_default
      worker_type      = pool.worker_type
      worker_pool_type = pool.worker_pool_type
    }
  ]
}
