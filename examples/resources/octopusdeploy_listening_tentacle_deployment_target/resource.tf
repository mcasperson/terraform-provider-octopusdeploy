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

resource "octopusdeploy_environment" "listening_tentacle_example" {
  name        = "Listening tentacle env (OK to delete)"
  description = "Environment used by the listening tentacle deployment target example"
}

resource "octopusdeploy_machine_policy" "listening_tentacle_example" {
  name = "Listening tentacle target machine policy (OK to delete)"
}

resource "octopusdeploy_listening_tentacle_deployment_target" "example" {
  environments                      = [octopusdeploy_environment.listening_tentacle_example.id]
  is_disabled                       = true
  machine_policy_id                 = octopusdeploy_machine_policy.listening_tentacle_example.id
  name                              = "Listening Tentacle Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"

  # the Tentacle listens on port 10933; it does not have to be reachable for
  # the target to be created
  tentacle_url = "https://tentacle.example.com:10933/"

  # the X509 thumbprint of the installed Tentacle; hex digits only
  thumbprint = "00112233445566778899AABBCCDDEEFF00112233"
}
