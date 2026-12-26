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

resource "octopusdeploy_entra_id_authentication_configuration" "example" {
  is_enabled      = true
  issuer          = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000"
  client_id       = "00000000-0000-0000-0000-000000000001"
  client_secret   = "client-secret"
  role_claim_type = "groups"

  # On a new Octopus Server, everybody in the tenant gets a user at their first sign-in.
  allow_auto_user_creation            = false
  require_email_domain_verified_claim = true
}
