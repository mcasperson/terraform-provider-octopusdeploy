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

resource "octopusdeploy_artifactory_generic_feed" "example" {
  feed_uri                       = "https://example.jfrog.io"
  password                       = "test-password"
  name                           = "Test Artifactory Generic Feed (OK to Delete)"
  username                       = "test-username"
  repository                     = "repo"
  layout_regex                   = "this is regex"
}
