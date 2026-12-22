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

resource "octopusdeploy_maven_feed" "example" {
  download_attempts              = 10
  download_retry_backoff_seconds = 20
  feed_uri                       = "https://repo.maven.apache.org/maven2/"
  password                       = "test-password"
  name                           = "Test Maven Feed (OK to Delete)"
  username                       = "test-username"
}
