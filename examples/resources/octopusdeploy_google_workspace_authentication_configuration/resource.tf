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

resource "octopusdeploy_google_workspace_authentication_configuration" "example" {
  is_enabled    = true
  client_id     = "000000000000-example.apps.googleusercontent.com"
  client_secret = "client-secret"
  hosted_domain = "example.com"
}
