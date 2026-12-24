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

# Fixtures for the data source to find. Feed names are limited to 44 characters.
resource "octopusdeploy_nuget_feed" "develop_one" {
  name                           = "Develop Feed One (OK to Delete)"
  feed_uri                       = "https://api.nuget.org/v3/index.json"
  download_attempts              = 5
  download_retry_backoff_seconds = 10
}

resource "octopusdeploy_nuget_feed" "develop_two" {
  name                           = "Develop Feed Two (OK to Delete)"
  feed_uri                       = "https://api.nuget.org/v3/index.json"
  download_attempts              = 5
  download_retry_backoff_seconds = 10
}

resource "octopusdeploy_nuget_feed" "release" {
  name                           = "Release Feed (OK to Delete)"
  feed_uri                       = "https://api.nuget.org/v3/index.json"
  download_attempts              = 5
  download_retry_backoff_seconds = 10
}

# ids and partial_name are applied together, so only the two "Develop" feeds are returned.
# The depends_on makes sure the read happens after the feeds exist.
data "octopusdeploy_feeds" "example" {
  feed_type    = "NuGet"
  ids          = [octopusdeploy_nuget_feed.develop_one.id, octopusdeploy_nuget_feed.develop_two.id, octopusdeploy_nuget_feed.release.id]
  partial_name = "Develop"
  skip         = 0
  take         = 100

  depends_on = [
    octopusdeploy_nuget_feed.develop_one,
    octopusdeploy_nuget_feed.develop_two,
    octopusdeploy_nuget_feed.release,
  ]
}

output "feed_names" {
  value = [for feed in data.octopusdeploy_feeds.example.feeds : feed.name]
}
