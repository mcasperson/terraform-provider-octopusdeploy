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

# A registry used with the credentials of a registry user. Octopus caps a feed
# name at 44 characters and keeps it unique within the space. Nothing contacts the
# registry while the feed is saved, so a wrong address or password only fails when
# the feed is used. `username` and `password` are required as a pair.
#
# Leave out `registry_path` unless deployments pull from another host than
# `feed_uri`. It is not a path inside the registry: Docker would look for
# `team/example-image` on Docker Hub.
resource "octopusdeploy_azure_container_registry" "username_password" {
  name                           = "Azure Container Registry with user"
  feed_uri                       = "https://example.azurecr.io"
  username                       = "example-azure-registry"
  password                       = "example-registry-password"
  download_attempts              = 3
  download_retry_backoff_seconds = 15
}

# The same kind of registry used with the OpenID Connect token Octopus issues. The
# client and tenant IDs name the Azure application that trusts the token. Its
# federated credential has to accept the audience below and the subject
# `space:<slug of the space>:feed:<slug of the feed>`. This cannot be combined with
# `username`, and `feed_uri` must not end in a slash.
resource "octopusdeploy_azure_container_registry" "oidc" {
  name     = "Azure Container Registry with OIDC"
  feed_uri = "https://example-oidc.azurecr.io"

  oidc_authentication = {
    client_id    = "11111111-1111-1111-1111-111111111111"
    tenant_id    = "22222222-2222-2222-2222-222222222222"
    audience     = "api://AzureADTokenExchange"
    subject_keys = ["feed", "space"]
  }
}

# Octopus cannot use an Azure Container Registry feed without credentials. Use a
# Docker feed for a registry that allows anonymous pulls.
resource "octopusdeploy_docker_container_registry" "anonymous" {
  name     = "Azure Container Registry anonymous"
  feed_uri = "https://example-anonymous.azurecr.io"
}
