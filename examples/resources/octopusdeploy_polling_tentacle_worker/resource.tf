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

# The uri is the subscription ID the Tentacle was registered with, written as
# poll://<subscription-id>/. The thumbprint is the Tentacle's certificate thumbprint.
resource "octopusdeploy_polling_tentacle_worker" "minimum" {
  name              = "polling-worker"
  machine_policy_id = octopusdeploy_machine_policy.example.id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.example.id]
  uri               = "poll://abcdefghij0123456789/"
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
}

resource "octopusdeploy_polling_tentacle_worker" "optionals" {
  name              = "polling-worker-disabled"
  machine_policy_id = octopusdeploy_machine_policy.example.id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.example.id]
  uri               = "poll://klmnopqrst0123456789/"
  thumbprint        = "1E4A2C3B5D6F7081928374655647382910ABCDEF"
  is_disabled       = true
}
