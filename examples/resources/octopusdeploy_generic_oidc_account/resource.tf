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

resource "octopusdeploy_generic_oidc_account" "example" {
  name                   = "Generic OpenID Connect Account (OK to Delete)"
  execution_subject_keys = ["space", "project"]
  audience               = "api://default"
}
