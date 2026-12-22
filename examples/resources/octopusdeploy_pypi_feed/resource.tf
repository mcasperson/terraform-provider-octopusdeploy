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

resource "octopusdeploy_pypi_feed" "example" {
  download_attempts              = 5
  download_retry_backoff_seconds = 10
  feed_uri                       = "https://pypi.example.com/simple/"
  name                           = "Internal PyPI index"
  password                       = "Password01!"
  username                       = "octopus-readonly"
}
