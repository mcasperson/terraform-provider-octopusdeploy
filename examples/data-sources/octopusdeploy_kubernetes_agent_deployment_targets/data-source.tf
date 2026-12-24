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

# Fixtures the data source reads back. The data source only sees targets that
# exist, so the lookup depends on the agent target and its environment.
resource "octopusdeploy_environment" "agent" {
  name        = "Kubernetes agent data source env (OK to delete)"
  description = "Environment used by the Kubernetes agent deployment target data source example"
}

resource "octopusdeploy_kubernetes_agent_deployment_target" "agent" {
  name         = "agent-data-source"
  environments = [octopusdeploy_environment.agent.id]
  roles        = ["role-1", "role-2"]
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"

  # the subscription id the agent was installed with; the agent polls Octopus
  # Server over it, so the endpoint never needs to be reachable from the server
  uri = "poll://abcdef0123456789/"

  communication_mode = "Polling"
}

data "octopusdeploy_kubernetes_agent_deployment_targets" "kubernetes_agent_deployment_targets" {
  depends_on = [octopusdeploy_kubernetes_agent_deployment_target.agent]

  # every filter is optional and they combine; these narrow the result to the agent above
  ids          = [octopusdeploy_kubernetes_agent_deployment_target.agent.id]
  environments = [octopusdeploy_environment.agent.id]
  partial_name = "agent-data"
  roles        = ["role-1"]
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"
  is_disabled  = false
}

output "kubernetes_agent_deployment_target_names" {
  value = [for target in data.octopusdeploy_kubernetes_agent_deployment_targets.kubernetes_agent_deployment_targets.kubernetes_agent_deployment_targets : target.name]
}
