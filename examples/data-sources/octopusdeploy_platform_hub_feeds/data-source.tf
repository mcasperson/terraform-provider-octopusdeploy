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

# Platform Hub feeds are system wide, so these fixtures are visible from every
# space. They exist only to give the data sources below something to read.
resource "octopusdeploy_platform_hub_feed" "registry" {
  name      = "Container registry"
  feed_type = "Docker"
  feed_uri  = "https://registry.example.com/images"
  username  = "octopus-deploy"
  password  = "an-example-access-token"
}

resource "octopusdeploy_platform_hub_feed" "packages" {
  name      = "Internal package feed"
  feed_type = "NuGet"
  feed_uri  = "https://packages.example.com/api/v3/index.json"
}

# every feed the Platform Hub holds; each read waits for the feeds above because
# a literal filter alone would be read while the plan is made, before they exist
data "octopusdeploy_platform_hub_feeds" "all" {
  depends_on = [
    octopusdeploy_platform_hub_feed.registry,
    octopusdeploy_platform_hub_feed.packages,
  ]
}

# the feed with exactly this name, which the provider matches itself because
# Octopus takes the name it is given as a filter rather than as the whole name of
# one feed
data "octopusdeploy_platform_hub_feeds" "registry" {
  name       = "Container registry"
  depends_on = [octopusdeploy_platform_hub_feed.registry]
}

# every feed whose name contains "registry"
data "octopusdeploy_platform_hub_feeds" "partial" {
  partial_name = "registry"
  depends_on   = [octopusdeploy_platform_hub_feed.registry]
}

# specific feeds by ID
data "octopusdeploy_platform_hub_feeds" "by_id" {
  ids = [
    octopusdeploy_platform_hub_feed.registry.id,
    octopusdeploy_platform_hub_feed.packages.id,
  ]
}

# every feed of one type, which is how the feeds of a type are read without
# naming each of them
data "octopusdeploy_platform_hub_feeds" "registries" {
  feed_types = ["Docker"]
  depends_on = [octopusdeploy_platform_hub_feed.registry]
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
