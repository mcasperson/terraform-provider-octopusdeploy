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

resource "octopusdeploy_azure_subscription_account" "example" {
  name            = "Azure subscription account (OK to Delete)"
  subscription_id = "00000000-0000-0000-0000-000000000000" # in lower case
  description     = "The example Azure subscription."

  # The deployments that can use this account. An account without environments can be used in
  # every environment of the space.
  environments                      = [octopusdeploy_environment.example.id]
  tenanted_deployment_participation = "TenantedOrUntenanted"
  tenants                           = [octopusdeploy_tenant.example.id]
  tenant_tags                       = ["${octopusdeploy_tag_set.example.name}/${octopusdeploy_tag.example.name}"]

  # The base64 of a PFX file that includes its private key and has no password. Without it, a
  # new account gets a certificate that Octopus generates, and an existing account keeps the
  # certificate it has.
  # certificate = filebase64("management-certificate.pfx")
}

# Another Azure cloud needs both endpoints as well.
resource "octopusdeploy_azure_subscription_account" "example_government" {
  name                    = "Azure US Government (OK to Delete)"
  subscription_id         = "00000000-0000-0000-0000-000000000001"
  azure_environment       = "AzureUSGovernment"
  management_endpoint     = "https://management.core.usgovcloudapi.net/"
  storage_endpoint_suffix = "core.usgovcloudapi.net"
  environments            = [octopusdeploy_environment.example.id]
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment (OK to Delete)"
}

resource "octopusdeploy_tag_set" "example" {
  name   = "Example tag set (OK to Delete)"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "example" {
  color      = "#6e6e6e"
  name       = "Example"
  sort_order = 1
  tag_set_id = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_tenant" "example" {
  name = "Example tenant (OK to Delete)"
}
