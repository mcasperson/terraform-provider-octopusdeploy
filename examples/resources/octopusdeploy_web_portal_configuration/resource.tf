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

resource "octopusdeploy_web_portal_configuration" "example" {
  security = {
    cors_whitelist                         = "https://dashboard.example.com"
    http_strict_transport_security_enabled = true
  }
  logging = {
    trusted_proxies = ["10.0.0.0/8"]
  }
}
