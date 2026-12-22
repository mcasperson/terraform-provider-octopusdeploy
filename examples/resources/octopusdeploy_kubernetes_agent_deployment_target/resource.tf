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

resource "octopusdeploy_environment" "agent" {
  name        = "Kubernetes agent env (OK to delete)"
  description = "Environment used by the Kubernetes agent deployment target examples"
}

resource "octopusdeploy_machine_policy" "agent" {
  name = "Kubernetes agent target machine policy (OK to delete)"
}

resource "octopusdeploy_tenant" "agent" {
  name = "Kubernetes agent target tenant (OK to delete)"
}

resource "octopusdeploy_kubernetes_agent_deployment_target" "minimal" {
  name         = "agent-minimal"
  environments = [octopusdeploy_environment.agent.id]
  roles        = ["role-1", "role-2"]
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"

  # the subscription id the agent was installed with; the agent polls Octopus
  # Server over it, so the endpoint never needs to be reachable from the server
  uri = "poll://abcdef0123456789/"

  communication_mode = "Polling"
}

resource "octopusdeploy_kubernetes_agent_deployment_target" "optionals" {
  name              = "agent-optionals"
  environments      = [octopusdeploy_environment.agent.id]
  roles             = ["role-1", "role-2"]
  thumbprint        = "1234567890ABCDEF1234567890ABCDEF12345678"
  uri               = "poll://fedcba9876543210/"
  machine_policy_id = octopusdeploy_machine_policy.agent.id
  default_namespace = "kubernetes-namespace"
  upgrade_locked    = true
  is_disabled       = true

  communication_mode = "Polling"
}

resource "octopusdeploy_kubernetes_agent_deployment_target" "tenanted_agent" {
  name                              = "agent-tenanted"
  environments                      = [octopusdeploy_environment.agent.id]
  roles                             = ["role-1", "role-2"]
  thumbprint                        = "1234567890ABCDEF1234567890ABCDEF12345678"
  uri                               = "poll://abcdef0123456789/"
  communication_mode                = "Polling"
  tenanted_deployment_participation = "TenantedOrUntenanted"
  tenants                           = [octopusdeploy_tenant.agent.id]
}
