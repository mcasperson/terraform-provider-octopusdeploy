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

resource "octopusdeploy_okta_authentication_configuration" "example" {
  is_enabled      = true
  issuer          = "https://example.okta.com"
  client_id       = "0oa000000000000000"
  client_secret   = "client-secret"
  role_claim_type = "groups"
}
