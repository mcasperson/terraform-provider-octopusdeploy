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

data "octopusdeploy_feeds" "example" {
  feed_type    = "NuGet"
  ids          = ["Feeds-123", "Feeds-321"]
  partial_name = "Develop"
  skip         = 5
  take         = 100
}