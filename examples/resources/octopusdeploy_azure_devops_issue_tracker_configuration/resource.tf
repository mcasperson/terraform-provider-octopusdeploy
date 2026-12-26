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
  # Octopus only reads work items while this is on.
  is_enabled = true

  # The list is written whole: a connection left out of it is removed.
  connections = [
    {
      # Every project of this organization uses this token. Octopus never returns
      # it, so leaving it out keeps the stored one, and "" clears it.
      base_url              = "https://dev.azure.com/example"
      personal_access_token = "personal-access-token"
      release_note_options = {
        release_note_prefix = "Release note:"
      }
    },
    {
      # Octopus uses the most specific connection only, so this project does not
      # fall back to the token or the prefix of the organization above.
      base_url              = "https://dev.azure.com/example/project"
      personal_access_token = "another-personal-access-token"
    }
  ]
}
