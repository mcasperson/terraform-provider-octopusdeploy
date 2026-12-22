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

resource "octopusdeploy_helm_feed" "example" {
  feed_uri = "https://charts.helm.sh/stable"
  password = "test-password"
  name     = "Test Helm Feed (OK to Delete)"
  username = "test-username"
}
