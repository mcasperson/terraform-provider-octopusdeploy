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

# Only name, application_id, subscription_id, tenant_id and password are required, but a
# real account is normally scoped, so this example creates the resources that the scope
# attributes name. Octopus checks that every environment and tenant ID exists in the
# space holding the account, refusing a missing one with `The following resources were
# not found: Environments-…`, and that each tenant tag names a tag in that space.
resource "octopusdeploy_environment" "example" {
  name = "Example Azure SP deployments (OK to Delete)"
}

resource "octopusdeploy_tag_set" "example" {
  name   = "Example Azure program (OK to Delete)"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

# tenant_tags entries are canonical tag names: 'TagSetName/TagName'. The tag set has to
# include the Tenant scope.
resource "octopusdeploy_tag" "example" {
  color      = "#6e6e6e"
  name       = "Beta"
  tag_set_id = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_tenant" "example" {
  name        = "Example Azure tenant (OK to Delete)"
  tenant_tags = [octopusdeploy_tag.example.canonical_tag_name]
}

# The name must be unique in the space and no longer than 200 characters, and Octopus
# trims surrounding whitespace from the name and from the three IDs, so write those
# values without padding - a padded value is stored trimmed and the configuration then
# never reaches an empty plan.
#
# application_id, subscription_id and tenant_id must each be a GUID; Octopus refuses
# anything else with `… ID should be a GUID in the format
# 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, a GUID written without hyphens included,
# while mixed case is accepted. tenant_id names the Microsoft Entra tenant that holds
# the application, and is not one of the Octopus tenants listed in `tenants`.
#
# The password is write-only: Octopus answers only whether it has one, so
# `terraform import` reads everything else and the first plan after the import writes the
# configured password back. Octopus refuses a write that gives it no password, on create
# and on modify, with `Must provide a Azure Service Principal key/password.`, so the
# password cannot be cleared. It does not contact Azure when the account is saved, so a
# placeholder value is stored until a step uses it.
#
# An account scoped with tenants or tenant tags cannot be `Untenanted` - Octopus rewrites
# the mode to `Tenanted` without reporting an error, so such a configuration never
# converges. `Tenanted` with neither tenants nor tenant tags is refused outright.
resource "octopusdeploy_azure_service_principal" "example" {
  name            = "Example Azure service principal account (OK to Delete)"
  description     = "Service principal used by the Azure steps in this space."
  application_id  = "11111111-1111-1111-1111-111111111111"
  subscription_id = "22222222-2222-2222-2222-222222222222"
  tenant_id       = "33333333-3333-3333-3333-333333333333"
  password        = "###########" # required; get from secure environment/store

  environments                      = [octopusdeploy_environment.example.id]
  tenants                           = [octopusdeploy_tenant.example.id]
  tenant_tags                       = [octopusdeploy_tag.example.canonical_tag_name]
  tenanted_deployment_participation = "Tenanted"

  # For a sovereign cloud, name the environment together with both of its endpoints.
  # Octopus requires both whenever an environment is named, refusing their absence with
  # `Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment
  # was selected` and the equivalent for the resource manager endpoint; this provider
  # rejects an environment that names either endpoint alone. Removing all three
  # attributes from the configuration clears them.
  #
  # azure_environment         = "AzureUSGovernment"
  # authentication_endpoint   = "https://login.microsoftonline.us/"
  # resource_manager_endpoint = "https://management.usgovcloudapi.net/"
}
