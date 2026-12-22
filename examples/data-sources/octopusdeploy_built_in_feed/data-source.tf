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

# Reads the built-in feed of the provider's space. Set space_id to read the feed
# of another space.
data "octopusdeploy_built_in_feed" "example" {
}

output "built_in_feed_id" {
  value = data.octopusdeploy_built_in_feed.example.feed_id
}

output "retention_days" {
  # Null when packages are kept forever.
  value = data.octopusdeploy_built_in_feed.example.delete_unreleased_packages_after_days
}
