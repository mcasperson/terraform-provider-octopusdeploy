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

# The data source only lists what the space already holds, so this example
# creates the polling tentacle deployment target it reads back. Without the
# depends_on below, Terraform can read the data source before the target exists
# and return nothing.
resource "octopusdeploy_environment" "polling_tentacle_data_source" {
  name        = "Polling tentacle data source env (OK to delete)"
  description = "Environment used by the polling tentacle deployment target data source example"
}

resource "octopusdeploy_machine_policy" "polling_tentacle_data_source" {
  name = "Polling tentacle data source machine policy (OK to delete)"
}

resource "octopusdeploy_polling_tentacle_deployment_target" "polling_tentacle_data_source" {
  environments                      = [octopusdeploy_environment.polling_tentacle_data_source.id]
  machine_policy_id                 = octopusdeploy_machine_policy.polling_tentacle_data_source.id
  name                              = "Polling Tentacle Data Source Target (OK to Delete)"
  roles                             = ["polling-data-source-role"]
  tenanted_deployment_participation = "Untenanted"

  # The polling subscription URI and X509 thumbprint do not need to resolve to
  # a running Tentacle for the target to be created.
  tentacle_url = "poll://fedcba9876543210/"
  thumbprint   = "ABCDEF0123456789ABCDEF0123456789ABCDEF01"
}

data "octopusdeploy_polling_tentacle_deployment_targets" "example" {
  # Matches the target created above by name.
  partial_name = "Polling Tentacle Data Source Target"
  skip         = 0
  take         = 10

  depends_on = [octopusdeploy_polling_tentacle_deployment_target.polling_tentacle_data_source]
}

output "polling_tentacle_deployment_target_names" {
  value = [for target in data.octopusdeploy_polling_tentacle_deployment_targets.example.polling_tentacle_deployment_targets : target.name]
}
