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

resource "octopusdeploy_user_role" "example" {
  can_be_deleted             = true
  description                = "Responsible for all development-related operations."
  granted_space_permissions  = ["DeploymentCreate", "DeploymentDelete", "DeploymentView"]
  granted_system_permissions = ["SpaceCreate"]
  name                       = "Developer Managers"
  space_permission_descriptions = [
    "Delete deployments (restrictable to Environments, Projects, Tenants)",
    "Deploy releases to target environments (restrictable to Environments, Projects, Tenants)",
    "View deployments (restrictable to Environments, Projects, Tenants)"
  ]
}
