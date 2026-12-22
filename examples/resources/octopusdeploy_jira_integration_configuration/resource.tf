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

resource "octopusdeploy_jira_integration_configuration" "example" {
  is_enabled         = true
  jira_instance_type = "Cloud"
  base_url           = "https://example.atlassian.net"
  password           = "jira-app-password"
  release_note_options = {
    username            = "octopus@example.com"
    password            = "api-token"
    release_note_prefix = "Release note:"
  }
}
