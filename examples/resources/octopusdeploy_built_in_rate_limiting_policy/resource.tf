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

resource "octopusdeploy_built_in_rate_limiting_policy" "authenticated_user" {
  slug                = "user"
  is_enabled          = true
  requests_per_minute = 1000
  burst_limit         = 100
  audit_mode          = false
}
