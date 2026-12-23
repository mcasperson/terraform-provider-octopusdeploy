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

resource "octopusdeploy_machine_policy" "example" {
  name = "Polling worker policy"
}

# Every space has a default worker pool. Use it rather than creating another
# pool for these example workers.
data "octopusdeploy_worker_pools" "default" {
  name = "Default Worker Pool"
}

# The uri is the subscription ID the Tentacle was registered with, written as
# poll://<subscription-id>/. The thumbprint is the Tentacle's certificate thumbprint.
resource "octopusdeploy_polling_tentacle_worker" "minimum" {
  name              = "polling-worker"
  machine_policy_id = octopusdeploy_machine_policy.example.id
  worker_pool_ids   = [data.octopusdeploy_worker_pools.default.worker_pools[0].id]
  uri               = "poll://abcdefghij0123456789/"
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
}

resource "octopusdeploy_polling_tentacle_worker" "optionals" {
  name              = "polling-worker-disabled"
  machine_policy_id = octopusdeploy_machine_policy.example.id
  worker_pool_ids   = [data.octopusdeploy_worker_pools.default.worker_pools[0].id]
  uri               = "poll://klmnopqrst0123456789/"
  thumbprint        = "1E4A2C3B5D6F7081928374655647382910ABCDEF"
  is_disabled       = true
}
