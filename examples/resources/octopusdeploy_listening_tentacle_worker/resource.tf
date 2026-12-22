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

resource "octopusdeploy_machine_policy" "listening_tentacle_worker" {
  name = "Listening tentacle worker machine policy (OK to delete)"
}

resource "octopusdeploy_static_worker_pool" "listening_tentacle_worker_first" {
  name        = "Listening tentacle worker pool one (OK to delete)"
  description = "First pool of listening tentacle workers"
  sort_order  = 42
}

resource "octopusdeploy_static_worker_pool" "listening_tentacle_worker_second" {
  name        = "Listening tentacle worker pool two (OK to delete)"
  description = "Second pool of listening tentacle workers"
  sort_order  = 43
}

resource "octopusdeploy_machine_proxy" "listening_tentacle_worker" {
  host     = "proxy.example.com"
  name     = "Listening tentacle worker proxy (OK to delete)"
  password = "Password01!" # required; get from secure environment/store
  port     = 8888
  username = "proxy_user"
}

resource "octopusdeploy_listening_tentacle_worker" "minimum" {
  machine_policy_id = octopusdeploy_machine_policy.listening_tentacle_worker.id
  name              = "listening_worker"
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  worker_pool_ids   = [octopusdeploy_static_worker_pool.listening_tentacle_worker_first.id, octopusdeploy_static_worker_pool.listening_tentacle_worker_second.id]

  # the address of the Tentacle, which does not have to be reachable for the
  # worker to be created
  uri = "https://tentacle.example.com:10933/"
}

resource "octopusdeploy_listening_tentacle_worker" "optionals" {
  is_disabled       = true
  machine_policy_id = octopusdeploy_machine_policy.listening_tentacle_worker.id
  name              = "optional_worker"
  proxy_id          = octopusdeploy_machine_proxy.listening_tentacle_worker.id
  thumbprint        = "ABCDEF1234567890ABCDEF1234567890ABCDEF12"
  worker_pool_ids   = [octopusdeploy_static_worker_pool.listening_tentacle_worker_first.id]
  uri               = "https://optional-tentacle.example.com:10933/"
}
