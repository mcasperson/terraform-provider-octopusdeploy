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

# A registry authenticated with the admin user of an Azure Container Registry.
# Octopus limits a feed name to 44 characters.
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
# The client and tenant IDs name the app registration that trusts the token, and
# the subject keys are limited to `space` and `feed`.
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
