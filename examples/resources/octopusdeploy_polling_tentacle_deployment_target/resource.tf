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

resource "octopusdeploy_environment" "polling_tentacle_example" {
  name        = "Polling tentacle env (OK to delete)"
  description = "Environment used by the polling tentacle deployment target example"
}

resource "octopusdeploy_machine_policy" "polling_tentacle_example" {
  name = "Polling tentacle target machine policy (OK to delete)"
}

resource "octopusdeploy_polling_tentacle_deployment_target" "example" {
  environments                      = [octopusdeploy_environment.polling_tentacle_example.id]
  is_disabled                       = true
  machine_policy_id                 = octopusdeploy_machine_policy.polling_tentacle_example.id
  name                              = "Polling Tentacle Deployment Target (OK to Delete)"
  roles                             = ["polling-role"]
  tenanted_deployment_participation = "Untenanted"

  # The polling subscription URI and X509 thumbprint do not need to resolve to
  # a running Tentacle for the target to be created.
  tentacle_url = "poll://abcdef0123456789/"
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"
}
