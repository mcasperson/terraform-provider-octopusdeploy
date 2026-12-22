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

resource "octopusdeploy_azure_devops_issue_tracker_configuration" "example" {
  is_enabled = true
  connections = [
    {
      base_url              = "https://dev.azure.com/example"
      personal_access_token = "personal-access-token"
      release_note_options = {
        release_note_prefix = "Release note:"
      }
    }
  ]
}
