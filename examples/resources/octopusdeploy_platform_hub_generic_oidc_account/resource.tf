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

resource "octopusdeploy_platform_hub_generic_oidc_account" "example" {
  name                   = "Generic OpenID Connect Account (OK to Delete)"
  description            = "My Generic OIDC account managed by terraform"
  execution_subject_keys = ["space", "project"]
  audience               = "api://default"
}
