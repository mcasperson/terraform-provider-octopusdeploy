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

resource "octopusdeploy_feed" "example" {
  download_attempts                    = 10
  download_retry_backoff_seconds       = 60
  feed_uri                             = "https://repo.maven.apache.org/maven2/"
  name                                 = "Test Maven Feed (OK to Delete)"
  package_acquisition_location_options = ["Server", "ExecutionTarget"]
  password                             = "password123"
  space_id                             = "Spaces-123"
  username                             = "john.smith@example.com"
}