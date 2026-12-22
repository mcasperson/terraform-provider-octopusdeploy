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

# A registry authenticated with a Google Cloud service account key. Both halves
# of the credential are needed: Octopus refuses a key with no user name, and the
# user name that reads that key is `_json_key`. Octopus limits a feed name to 44
# characters.
resource "octopusdeploy_google_container_registry" "service_account_key" {
  name                           = "Google Container Registry with key"
  feed_uri                       = "https://gcr.io"
  registry_path                  = "example-project/example-image"
  username                       = "_json_key"
  password                       = "contents of the service account key file"
  download_attempts              = 4
  download_retry_backoff_seconds = 20
}

# The same registry reached with the OpenID Connect token Octopus mints, which
# needs no stored key. The audience is the one the workload identity pool accepts
# from this Octopus instance, and the subject keys are limited to `space` and
# `feed`.
resource "octopusdeploy_google_container_registry" "oidc" {
  name          = "Google Container Registry with OIDC"
  feed_uri      = "https://gcr.io"
  registry_path = "example-project/example-image"

  oidc_authentication = {
    audience     = "octopus-deploy"
    subject_keys = ["feed", "space"]
  }
}
