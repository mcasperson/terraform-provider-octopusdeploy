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

resource "octopusdeploy_jira_service_management_integration_configuration" "example" {
  is_enabled            = true
  work_notes_is_enabled = true
  connections = [
    {
      connection_name = "Production"
      base_url        = "https://example.atlassian.net"
      username        = "octopus@example.com"
      token           = "api-token"
    }
  ]
}
