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

resource "octopusdeploy_authorization_server_configuration" "example" {
  is_redirect_uri_allowlist_enabled = true
  allow_loopback_redirect_uris      = true
  allowed_redirect_uri_idn_hosts    = ["tools.example.com"]
}
