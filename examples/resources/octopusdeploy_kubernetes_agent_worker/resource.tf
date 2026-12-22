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

# A worker belongs to at least one worker pool, so the pools it names are
# created here rather than looked up by an id that only exists on one server.
resource "octopusdeploy_static_worker_pool" "kubernetes_agents" {
  name        = "Kubernetes agent workers (OK to delete)"
  description = "Pools the Kubernetes agent worker examples belong to"
}

resource "octopusdeploy_static_worker_pool" "kubernetes_agent_backups" {
  name        = "Kubernetes agent backup workers (OK to delete)"
  description = "Second pool, to show a worker that belongs to more than one"
}

resource "octopusdeploy_machine_policy" "kubernetes_agents" {
  name = "Kubernetes agent worker policy (OK to delete)"
}

resource "octopusdeploy_kubernetes_agent_worker" "minimal" {
  name            = "kubernetes-agent-worker-minimal"
  thumbprint      = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  uri             = "poll://kcxzcv2fpsxkn6tk9u6d/"
  worker_pool_ids = [octopusdeploy_static_worker_pool.kubernetes_agents.id]

  # the agent polls Octopus Server over the subscription URI, so the agent
  # itself never has to be reachable from the server
  communication_mode = "Polling"
}

resource "octopusdeploy_kubernetes_agent_worker" "optionals" {
  name                = "kubernetes-agent-worker-optionals"
  thumbprint          = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  uri                 = "poll://kcxzcv2fpsxkn6tk9u6d/"
  worker_pool_ids     = [octopusdeploy_static_worker_pool.kubernetes_agents.id, octopusdeploy_static_worker_pool.kubernetes_agent_backups.id]
  machine_policy_id   = octopusdeploy_machine_policy.kubernetes_agents.id
  upgrade_locked      = true
  is_disabled         = true
  communication_mode  = "Polling"
}
