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
  # These settings belong to the whole Octopus Server, not to one space.
  # Octopus gives every connection an Id of its own, and the provider matches it
  # to the configured connection by base_url, so a URL may only be named once and
  # changing one replaces the connection and loses the token it holds. The list is
  # written whole: a connection left out of it is removed.
  is_enabled = true
  connections = [
    {
      base_url              = "https://dev.azure.com/example"
      # Octopus never returns the token, so leaving it out keeps the stored one
      # rather than clearing it; set it to "" to clear it.
      personal_access_token = "personal-access-token"
      release_note_options = {
        release_note_prefix = "Release note:"
      }
    },
    {
      base_url = "https://dev.azure.com/example/repo"
    }
  ]
}
