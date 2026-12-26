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

# Replace the three IDs and the password with those of your app registration. Octopus only
# checks that the IDs are GUIDs and does not contact Azure when it saves the account, so a
# wrong value first fails when a step signs in. tenant_id is the Microsoft Entra tenant,
# and not one of the Octopus tenants in `tenants`.
#
# Octopus never returns the password, so an import does not read it. Use trimspace() for a
# password that comes from a file, because Octopus keeps the line break at its end.
#
# An account without environments can be used in every environment of the space, so name
# the ones that need it.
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

  # For another Azure cloud, set all three. They must belong to the same cloud, and the
  # authentication endpoint has to end with a slash.
  #
  # azure_environment         = "AzureUSGovernment"
  # authentication_endpoint   = "https://login.microsoftonline.us/"
  # resource_manager_endpoint = "https://management.usgovcloudapi.net/"
}
