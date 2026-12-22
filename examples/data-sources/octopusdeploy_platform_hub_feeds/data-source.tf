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

# every feed the Platform Hub holds; Platform Hub feeds are system wide, so a
# space does not narrow them
data "octopusdeploy_platform_hub_feeds" "all" {}

# the feed with exactly this name, which the provider matches itself because
# Octopus takes the name it is given as a filter rather than as the whole name of
# one feed
data "octopusdeploy_platform_hub_feeds" "registry" {
  name = "Container registry"
}

# every feed whose name contains "registry"
data "octopusdeploy_platform_hub_feeds" "partial" {
  partial_name = "registry"
}

# specific feeds by ID
data "octopusdeploy_platform_hub_feeds" "by_id" {
  ids = ["PlatformHubFeeds-1", "PlatformHubFeeds-2"]
}

# every feed of one type, which is how the address of a registry is read without
# naming it
data "octopusdeploy_platform_hub_feeds" "registries" {
  feed_types = ["AwsElasticContainerRegistry"]
}

output "feed_uris" {
  value = {
    for feed in data.octopusdeploy_platform_hub_feeds.all.platform_hub_feeds :
    feed.name => feed.feed_uri
  }
}

output "registry_address" {
  value = try(data.octopusdeploy_platform_hub_feeds.registry.platform_hub_feeds[0].feed_uri, null)
}

output "authenticated_feeds" {
  value = [
    for feed in data.octopusdeploy_platform_hub_feeds.all.platform_hub_feeds :
    feed.name
    if feed.username != null
  ]
}
