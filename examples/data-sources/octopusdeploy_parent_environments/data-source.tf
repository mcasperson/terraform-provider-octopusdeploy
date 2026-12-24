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

resource "octopusdeploy_parent_environment" "example" {
  name     = "Terraform Parent Environment"
  space_id = "Spaces-1"
  automatic_deprovisioning_rule = {
    days  = 7
    hours = 0
  }
}

data "octopusdeploy_parent_environments" "example" {
  partial_name = "Terraform Parent"
  skip         = 0
  take         = 10

  # Read the parent environments only after the example environment exists.
  depends_on = [octopusdeploy_parent_environment.example]
}

output "parent_environment_names" {
  value = [for environment in data.octopusdeploy_parent_environments.example.parent_environments : environment.name]
}
