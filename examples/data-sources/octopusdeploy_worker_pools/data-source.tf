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

# A read that names neither `skip` nor `take` asks for every worker pool in the
# space; Octopus would otherwise answer only its first page of 10. Every space
# has a default pool, so the read answers even before any pool has been created.
# Narrow the result with `name` (an exact match, in any case), `partial_name` or
# `ids`, or page with `skip` and `take`.
data "octopusdeploy_worker_pools" "example" {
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