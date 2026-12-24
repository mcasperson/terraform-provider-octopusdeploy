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

resource "octopusdeploy_environment" "deployment_targets_example" {
  name        = "Deployment targets DS environment (OK to delete)"
  description = "Environment used by the deployment targets data source example"
}

# The target is a cloud region target because it needs no agent or connection:
# Octopus never health-checks it, so the data source can read it straight away.
resource "octopusdeploy_cloud_region_deployment_target" "deployment_targets_example" {
  environments                      = [octopusdeploy_environment.deployment_targets_example.id]
  name                              = "Deployment Targets Data Source Example (OK to Delete)"
  roles                             = ["Deployment targets example"]
  tenanted_deployment_participation = "Untenanted"
}

# The ids filter names the target, so the read waits until it exists. The
# partial_name filter is matched by Octopus, and the data source returns every
# deployment target that matches, whatever its communication style.
data "octopusdeploy_deployment_targets" "example" {
  ids          = [octopusdeploy_cloud_region_deployment_target.deployment_targets_example.id]
  partial_name = "Deployment Targets Data Source Example"
  skip         = 0
  take         = 10
}

output "deployment_target_names" {
  description = "The names of the deployment targets that match the filter"
  value       = [for target in data.octopusdeploy_deployment_targets.example.deployment_targets : target.name]
}
