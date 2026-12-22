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

resource "octopusdeploy_generic_oidc_authentication_configuration" "example" {
  is_enabled    = true
  display_name  = "Company SSO"
  issuer        = "https://sso.example.com"
  client_id     = "octopus"
  client_secret = "client-secret"
  scopes        = ["openid", "profile", "email"]
}
