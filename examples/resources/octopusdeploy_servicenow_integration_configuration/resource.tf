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

resource "octopusdeploy_servicenow_integration_configuration" "example" {
  is_enabled            = true
  work_notes_is_enabled = true
  connections = [
    {
      connection_name     = "Production"
      base_url            = "https://example.service-now.com"
      oauth_client_id     = "client-id"
      oauth_client_secret = "client-secret"
      username            = "octopus"
      user_password       = "password"
    }
  ]
}
