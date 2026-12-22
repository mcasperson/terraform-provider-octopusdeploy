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

resource "octopusdeploy_github_issue_tracker_configuration" "example" {
  is_enabled = true
  base_url   = "https://github.com"
  release_note_options = {
    password            = "personal-access-token"
    release_note_prefix = "Release note:"
  }
}
