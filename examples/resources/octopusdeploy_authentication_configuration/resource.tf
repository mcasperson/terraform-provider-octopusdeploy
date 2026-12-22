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

resource "octopusdeploy_authentication_configuration" "example" {
  session_timeout_in_seconds          = 3600
  maximum_session_duration_in_seconds = 86400
  api_key_default_expiry_days         = 90
  api_key_max_expiry_days             = 180
  trusted_redirect_urls               = ["https://octopus.example.com"]
}
