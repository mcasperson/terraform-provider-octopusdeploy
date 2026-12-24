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
  # Leave can_be_deleted and the *_permission_descriptions attributes out: Octopus
  # sets them itself, and writing them can never converge.
  description                = "Responsible for all development-related operations."
  granted_space_permissions  = ["DeploymentCreate", "DeploymentDelete", "DeploymentView"]
  granted_system_permissions = ["SpaceCreate"]
  name                       = "Developer Managers"
}
