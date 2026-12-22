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

# The name is unique within the space. Octopus gives every Azure subscription account a
# management certificate, generating a self-signed one when the configuration names none,
# and the common name of that generated certificate is "Octopus Deploy - <account name>",
# which RFC 5280 caps at 64 characters. An account that does not name a certificate
# therefore cannot be named longer than 47 characters; naming one raises the limit to the
# 200 characters Octopus applies to every account name.
#
# subscription_id is stored as text, but it travels to Octopus as a GUID, so Octopus keeps
# the canonical lower-case form. Write it that way: "ABCDEF01-..." is stored as
# "abcdef01-..." and the apply fails with an inconsistent result.
resource "octopusdeploy_azure_subscription_account" "example" {
  name            = "Azure subscription account (OK to Delete)"
  subscription_id = "00000000-0000-0000-0000-000000000000"
  description     = "The example Azure subscription."

  # Scoping an account to tenants or tenant tags makes "Untenanted" unattainable: Octopus
  # rewrites the mode without reporting an error, so such a configuration never reaches an
  # empty plan. "Tenanted" naming neither tenants nor tenant tags is refused.
  tenanted_deployment_participation = "TenantedOrUntenanted"

  # Octopus keeps the scope lists in the account document, so they round-trip in the order
  # written. A tag or a tenant the account uses cannot be deleted before the account.
  environments = [octopusdeploy_environment.example.id]
  tenants      = [octopusdeploy_tenant.example.id]
  tenant_tags  = ["${octopusdeploy_tag_set.example.name}/${octopusdeploy_tag.example.name}"]

  # certificate_thumbprint is computed by Octopus from the certificate it holds, so leave it
  # out: any value written here is discarded, and the apply fails unless it happens to match
  # the thumbprint Octopus computed.
  #
  # certificate holds the base64 of a PFX that includes its private key and has no password.
  # Octopus never returns it, so an import cannot read it and the first apply after an import
  # writes it back. Keep naming it: an account whose configuration never does gets a freshly
  # generated self-signed certificate on every apply.
  # certificate = filebase64("management-certificate.pfx")
}

# An isolated Azure cloud requires both endpoints as well. Octopus refuses the account
# without them ("Service Management Endpoint Base URI can't be empty if an isolated Azure
# Environment was selected"), as does this provider, while planning. Clearing the cloud
# means clearing both endpoints in the same apply.
# resource "octopusdeploy_azure_subscription_account" "example_government" {
#   name                    = "Azure US Government subscription (OK to Delete)"
#   subscription_id         = "00000000-0000-0000-0000-000000000001"
#   azure_environment       = "AzureUSGovernment"
#   management_endpoint     = "https://management.core.usgovcloudapi.net/"
#   storage_endpoint_suffix = "core.usgovcloudapi.net"
# }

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
