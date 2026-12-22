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

resource "octopusdeploy_oci_registry_feed" "example" {
  feed_uri                       = "oci://test-registry.docker.io"
  password                       = "test-password"
  name                           = "Test oci Registry Feed (OK to Delete)"
  username                       = "test-username"
}
