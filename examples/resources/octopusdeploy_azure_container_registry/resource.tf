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

# A registry pulled with the credentials of a registry user. Octopus caps a feed
# name at 44 characters and keeps it unique within the space, trims `feed_uri` as
# it stores it (so never write it with padding), and accepts 1 to 5 download
# attempts with a back off of 0 to 3600 seconds. Nothing contacts the registry
# while the feed is saved, so an unreachable URI stores fine and only fails when a
# step pulls an image. `username` and `password` are required as a pair.
resource "octopusdeploy_azure_container_registry" "username_password" {
  name                           = "Azure Container Registry with user"
  feed_uri                       = "https://example.azurecr.io"
  registry_path                  = "team/example-image"
  username                       = "example-azure-registry"
  password                       = "example-registry-password"
  download_attempts              = 3
  download_retry_backoff_seconds = 15
}

# The same kind of registry reached with the OpenID Connect token Octopus mints.
# Octopus stores this block only for a registry that names no `username`, so the
# two authentication modes cannot be configured together. The client and tenant IDs
# name the app registration that trusts the token and are stored unvalidated; the
# subject keys are limited to `space` and `feed`.
resource "octopusdeploy_azure_container_registry" "oidc" {
  name          = "Azure Container Registry with OIDC"
  feed_uri      = "https://example-oidc.azurecr.io"
  registry_path = "team/example-image"

  oidc_authentication = {
    client_id    = "11111111-1111-1111-1111-111111111111"
    tenant_id    = "22222222-2222-2222-2222-222222222222"
    audience     = "api://AzureADTokenExchange"
    subject_keys = ["feed", "space"]
  }
}

# A registry whose images are pulled anonymously, which needs no credentials and no
# `oidc_authentication` block. Switching an existing registry to or from this mode
# changes the attributes of the old mode in the same apply - dropping the password
# while keeping the username is refused.
resource "octopusdeploy_azure_container_registry" "anonymous" {
  name     = "Azure Container Registry anonymous"
  feed_uri = "https://example-anonymous.azurecr.io"
}
