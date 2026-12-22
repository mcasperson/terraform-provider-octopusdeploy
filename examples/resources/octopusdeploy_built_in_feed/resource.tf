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

# Every space has exactly one built-in feed. This resource adopts it and manages
# its retention settings; destroying the resource leaves the feed and its settings
# in place.
resource "octopusdeploy_built_in_feed" "example" {
  # Delete packages that no release uses after 30 days. Leave this out to keep
  # packages forever.
  delete_unreleased_packages_after_days = 30

  # Also delete packages associated with releases (packages of releases shown on
  # the dashboard are always kept).
  delete_packages_associated_with_releases = false

  # Periodically re-index package files held on disk into the repository index.
  is_built_in_repo_sync_enabled = false
}

# The feed ID can be used wherever a step or package reference needs a feed.
output "built_in_feed_id" {
  value = octopusdeploy_built_in_feed.example.feed_id
}
