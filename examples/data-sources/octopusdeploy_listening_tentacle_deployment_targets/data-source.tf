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
  name        = "Listening tentacle data source env (OK to delete)"
  description = "Environment used by the listening tentacle deployment targets data source example"
}

resource "octopusdeploy_machine_policy" "listening_tentacle_example" {
  name = "Listening tentacle data source machine policy (OK to delete)"
}

resource "octopusdeploy_listening_tentacle_deployment_target" "example" {
  environments                      = [octopusdeploy_environment.listening_tentacle_example.id]
  machine_policy_id                 = octopusdeploy_machine_policy.listening_tentacle_example.id
  name                              = "Listening Tentacle Data Source Example (OK to Delete)"
  roles                             = ["Development Team"]
  tenanted_deployment_participation = "Untenanted"
  tentacle_url                      = "https://tentacle.example.com:10933/"
  thumbprint                        = "00112233445566778899AABBCCDDEEFF00112233"
}

data "octopusdeploy_listening_tentacle_deployment_targets" "listening_tentacle_deployment_targets" {
  # the data source reads every target in the space, so depends_on makes the
  # read wait for the target above to be created
  depends_on = [octopusdeploy_listening_tentacle_deployment_target.example]

  # filters are optional; each one narrows the results
  partial_name = "Listening Tentacle Data Source Example"
  # deployment_id   = "Deployments-123"
  # environments    = ["Environments-123", "Environments-321"]
  # health_statuses = ["HasWarnings"]
  # ids             = ["Machines-123", "Machines-321"]
  # is_disabled     = false
  # name            = "Listening Tentacle (OK to Delete)"
  # roles           = ["Roles-123", "Roles-321"]
  # shell_names     = []
  # skip            = 5
  # take            = 100
  # tenant_tags     = []
  # tenants         = []
  # thumbprint      = ""
}

output "listening_tentacle_deployment_target_names" {
  value = [for target in data.octopusdeploy_listening_tentacle_deployment_targets.listening_tentacle_deployment_targets.listening_tentacle_deployment_targets : target.name]
}
