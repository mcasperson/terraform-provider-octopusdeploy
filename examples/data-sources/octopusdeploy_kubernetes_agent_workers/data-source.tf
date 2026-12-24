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

# The data source only finds workers that already exist, so this example creates
# one to find. The depends_on makes Terraform read the data source after the worker
# exists; without it the read happens during planning and returns an empty list.
resource "octopusdeploy_static_worker_pool" "kubernetes_agents" {
  name        = "Kubernetes agent data source (OK to delete)"
  description = "Pool the Kubernetes agent worker data source example reads from"
}

resource "octopusdeploy_kubernetes_agent_worker" "example" {
  name            = "kubernetes-agent-worker-data-source"
  thumbprint      = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  uri             = "poll://kcxzcv2fpsxkn6tk9u6d/"
  worker_pool_ids = [octopusdeploy_static_worker_pool.kubernetes_agents.id]

  communication_mode = "Polling"
}

data "octopusdeploy_kubernetes_agent_workers" "example" {
  partial_name = "kubernetes-agent-worker-data-source"
  skip         = 0
  take         = 10

  depends_on = [octopusdeploy_kubernetes_agent_worker.example]
}
