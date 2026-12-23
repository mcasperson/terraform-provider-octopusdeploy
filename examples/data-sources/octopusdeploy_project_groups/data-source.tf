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

resource "octopusdeploy_project_group" "example" {
  description = "The development project group."
  name        = "Development Project Group (OK to Delete)"
}

data "octopusdeploy_project_groups" "example" {
  ids        = [octopusdeploy_project_group.example.id]
  depends_on = [octopusdeploy_project_group.example]
}
