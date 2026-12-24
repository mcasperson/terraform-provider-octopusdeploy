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
  name = "Example machine policy"
}

resource "octopusdeploy_static_worker_pool" "example" {
  name        = "Example worker pool"
  description = "Pool holding the example listening worker"
  sort_order  = 99
}

resource "octopusdeploy_listening_tentacle_worker" "example" {
  name              = "Example listening worker"
  machine_policy_id = octopusdeploy_machine_policy.example.id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.example.id]
  uri               = "https://example.test/"
  thumbprint        = "abcdef"
}

# The ids filter names the worker, so the read waits for it to be created.
data "octopusdeploy_workers" "example" {
  ids                  = [octopusdeploy_listening_tentacle_worker.example.id]
  communication_styles = ["TentaclePassive"]
  partial_name         = "Example listening"
  take                 = 10
}

output "worker_names" {
  value = [for worker in data.octopusdeploy_workers.example.workers : worker.name]
}
