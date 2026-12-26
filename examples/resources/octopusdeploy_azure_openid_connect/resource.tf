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

# Replace the three IDs with those of your app registration. Octopus only checks that
# they are GUIDs and does not contact Azure when it saves the account, so a wrong ID
# first fails when a step signs in.
#
# The audience, and the subject that Octopus builds from the subject keys, must be
# equal to those of the federated credential in Azure. Octopus leaves a key it does not
# know out of the subject, so the plan warns about it.
#
# azure_environment needs both endpoints, and all three must belong to the same cloud.
# Leave all three out for the public Azure cloud.
#
# An account without environments can be used in every environment of the space, so
# name the ones that need it.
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

  # At most ten. The values can use Octopus variables.
  custom_claims = {
    team = "platform"
  }
}
