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

# The environments, tenants and tenant tags an account is scoped to are named by
# their IDs and canonical tag names, so this example creates them rather than
# quoting IDs that already exist. Octopus checks that every environment and tenant
# ID exists in the account's space - an unknown one is refused with 'The following
# resources were not found: Environments-...' - and that each tenant tag names a tag
# that exists, refused otherwise with 'Unable to find matching tag from canonical
# tag name ...'. It also refuses to delete a tenant or a tag that an account still
# names, so the account is destroyed before these fixtures.
resource "octopusdeploy_environment" "example" {
  name = "Example Azure OIDC environment (OK to Delete)"
}

resource "octopusdeploy_tag_set" "example" {
  name   = "Example Azure OIDC Program (OK to Delete)"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

# tenant_tags entries are canonical tag names: 'TagSetName/TagName'.
resource "octopusdeploy_tag" "example" {
  color      = "#6e6e6e"
  name       = "Beta"
  tag_set_id = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_tenant" "example" {
  name        = "Example Azure OIDC tenant (OK to Delete)"
  tenant_tags = [octopusdeploy_tag.example.canonical_tag_name]
}

# The name must be unique in the space and no longer than 200 characters: a
# duplicate is refused with 'This account name has already been used. Please choose
# a different name.' and a longer one with 'Name is too long. Maximum length is 200
# characters.'. Octopus trims surrounding whitespace from the name, the three GUIDs
# and the endpoints, so write those values without any padding - a padded value is
# stored trimmed and then disagrees with the configuration in every later plan.
#
# The three identifiers only have to look like GUIDs: Octopus refuses anything else
# with 'Application ID should be a GUID in the format
# xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.', and the matching message for the tenant and
# subscription IDs, accepts lower-case hex, and never contacts Azure while the
# account is saved. A wrong app registration, tenant or subscription therefore only
# fails when a step assumes the role. Swap the values below for those of a real app
# registration before using this snippet.
#
# The subject keys are unchecked as well - 'nonsense' is stored as written - and only
# matter when Octopus mints the token.
#
# Octopus applies its own audience of api://AzureADTokenExchange to an account that
# names none and always reports one, so writing an empty audience does not clear it:
# the default comes back. The attribute may be omitted, which leaves Octopus in
# charge of it.
#
# Naming an Azure environment makes Octopus require both endpoints, refusing their
# absence with 'Active Directory Endpoint Base Uri can't be empty if an isolated
# Azure Environment was selected' and 'Resource Management Endpoint Base Uri can't be
# empty if an isolated Azure Environment was selected'. Octopus stores the name
# without checking it, so only this provider rejects a misspelling, and it never
# rejects the endpoints beyond HTTPS here - Octopus accepts plain HTTP. Dropping the
# attribute from the configuration changes nothing: Octopus keeps the name it holds
# and this resource cannot clear it, and while it holds one, Octopus refuses a write
# that leaves either endpoint out, so both must stay in the configuration.
#
# An account scoped to tenants or tenant tags cannot be Untenanted: Octopus rewrites
# the mode to Tenanted without reporting an error, and the configuration never
# reaches an empty plan. Tenanted with neither tenants nor tenant tags is refused
# with 'You must associate this item with tenants to use Tenanted deployment mode.'
#
# Octopus keeps up to ten custom claims on this account type - refused beyond that
# with 'Custom claims must be 10 or fewer.' - which this resource cannot express; the
# claims it does accept are on octopusdeploy_aws_openid_connect_account.
resource "octopusdeploy_azure_openid_connect" "example" {
  name                              = "Example Azure OIDC account (OK to Delete)"
  description                       = "Reaches Azure without storing a secret (OK to Delete)"
  application_id                    = "3e2b1c9a-77d4-4f0a-9d2e-6a4b1c0f5e11"
  subscription_id                   = "a5c0e7d2-2b98-4f47-98b0-3f6d9e2b7c50"
  tenant_id                         = "b1f4d67a-3c58-4e1d-9a06-72c8e4b91d3f"
  audience                          = "api://AzureADTokenExchange"
  azure_environment                 = "AzureCloud"
  authentication_endpoint           = "https://login.microsoftonline.com/"
  resource_manager_endpoint         = "https://management.azure.com/"
  account_test_subject_keys         = ["space", "type"]
  execution_subject_keys            = ["space", "project"]
  health_subject_keys               = ["space", "target", "type"]
  environments                      = [octopusdeploy_environment.example.id]
  tenants                           = [octopusdeploy_tenant.example.id]
  tenant_tags                       = [octopusdeploy_tag.example.canonical_tag_name]
  tenanted_deployment_participation = "TenantedOrUntenanted"
}
