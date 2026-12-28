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
#
# A deployment pulls `<registry_path>/<package>:<version>`, so the registry_path
# is the host and the project of the image, and the package of a step is the name
# of the image, such as `hello-world`. Octopus never contacts the registry while
# the feed is saved, so a wrong address only fails when the feed is used.
resource "octopusdeploy_google_container_registry" "service_account_key" {
  name                           = "Google Container Registry with key"
  feed_uri                       = "https://gcr.io"
  registry_path                  = "gcr.io/example-project"
  username                       = "_json_key"
  password                       = "contents of the service account key file"
  download_attempts              = 4
  download_retry_backoff_seconds = 20
}

# The same registry reached with the OpenID Connect token Octopus mints, which
# needs no stored key. The audience is the one the workload identity pool accepts
# from this Octopus instance, and the subject keys are limited to `space` and
# `feed`. A feed without an audience can never download an image, because the
# exchange of the token needs one.
resource "octopusdeploy_google_container_registry" "oidc" {
  name          = "Google Container Registry with OIDC"
  feed_uri      = "https://gcr.io"
  registry_path = "gcr.io/example-project"

  oidc_authentication = {
    audience     = "//iam.googleapis.com/projects/example-project/locations/global/workloadIdentityPools/octopus/providers/octopus"
    subject_keys = ["feed", "space"]
  }
}