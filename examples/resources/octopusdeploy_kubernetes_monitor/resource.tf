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

resource "octopusdeploy_environment" "example" {
  name = "Kubernetes monitor example environment"
}

resource "octopusdeploy_kubernetes_agent_deployment_target" "example" {
  name               = "Kubernetes monitor example agent"
  environments       = [octopusdeploy_environment.example.id]
  roles              = ["k8s-agent-example"]
  thumbprint         = "1234567890ABCDEF1234567890ABCDEF12345678"
  uri                = "poll://kubernetes-monitor-example/"
  communication_mode = "Polling"
}

resource "octopusdeploy_kubernetes_monitor" "example" {
  # Use a unique UUID for each real agent installation.
  installation_id = "2f6d9c4a-7e1b-4c8d-9a2f-5e6b8c1d4a70"
  machine_id      = octopusdeploy_kubernetes_agent_deployment_target.example.id
}
