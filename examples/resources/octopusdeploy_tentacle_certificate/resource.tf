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
  name        = "Tentacle cert example (OK to delete)"
  description = "Environment used by the Tentacle certificate example"
}

resource "octopusdeploy_tentacle_certificate" "example" {}

# Changing any dependency replaces the certificate. The dependency cannot be the
# target that uses this certificate's thumbprint, because that would be a cycle,
# so it names the environment the target is deployed to instead.
resource "octopusdeploy_tentacle_certificate" "example_with_dependencies" {
  dependencies = {
    "environment" = octopusdeploy_environment.agent.id
  }
}

# Usage
resource "octopusdeploy_kubernetes_agent_deployment_target" "agent" {
  name         = "agent"
  environments = [octopusdeploy_environment.agent.id]
  roles        = ["role-1", "role-2"]
  thumbprint   = octopusdeploy_tentacle_certificate.example_with_dependencies.thumbprint
  uri          = "poll://kcxzcv2fpsxkn6tk9u6d/"
}