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

resource "octopusdeploy_static_worker_pool" "example" {
  name        = "Polling workers"
  description = "Workers that poll the Octopus Server for work"
}

resource "octopusdeploy_polling_tentacle_worker" "example" {
  name              = "polling-worker"
  machine_policy_id = octopusdeploy_machine_policy.example.id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.example.id]
  uri               = "poll://abcdefghij0123456789/"
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
}

# Only workers with the TentacleActive (polling) communication style are returned.
data "octopusdeploy_polling_tentacle_workers" "example" {
  partial_name = "polling-worker"
  depends_on   = [octopusdeploy_polling_tentacle_worker.example]
}

output "polling_worker_ids" {
  value = data.octopusdeploy_polling_tentacle_workers.example.polling_tentacle_workers[*].id
}
