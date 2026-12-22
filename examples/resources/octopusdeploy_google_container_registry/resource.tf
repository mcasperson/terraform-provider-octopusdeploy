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

resource "octopusdeploy_google_container_registry" "example" {
  name                           = "Test Google Container Registry (OK to Delete)"
  feed_uri                       = "https://google.docker.test"
  registry_path                  = "testing/test-image"
  password                       = "google authentication key file contents (json)"
  download_attempts              = 4
  download_retry_backoff_seconds = 20
}

resource "octopusdeploy_google_container_registry" "example_with_oidc" {
  name          = "Test Google Container Registry (OK to Delete)"
  feed_uri      = "https://google.docker.test"
  registry_path = "testing/test-image"
  oidc_authentication = {
    audience      = "audience"
    subject_keys = ["feed", "space"]
  }
}
