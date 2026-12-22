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

data "octopusdeploy_user_roles" "example" {
  ids          = ["UserRoles-123", "UserRoles-321"]
  partial_name = "Administra"
  skip         = 5
  take         = 100
}