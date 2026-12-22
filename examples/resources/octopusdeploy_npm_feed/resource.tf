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

resource "octopusdeploy_npm_feed" "example" {
  download_attempts              = 5
  download_retry_backoff_seconds = 10
  feed_uri                       = "https://npm.example.com/repository/npm-internal/"
  name                           = "Internal NPM registry"
  password                       = "Password01!"
  username                       = "octopus-readonly"
}
