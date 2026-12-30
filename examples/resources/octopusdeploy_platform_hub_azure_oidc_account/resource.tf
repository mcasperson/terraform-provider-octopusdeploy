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

# Octopus mints an OpenID Connect token for the Azure subscription named here, so
# the account stores no client secret. The subject keys say which claims go into
# that token: `space`, `project-group`, `environment`, `project`, `tenant`,
# `runbook`, `account` and `type` when it is used, `space`, `account`, `target`
# and `type` for a health check, and `space`, `account` and `type` for an account
# test. Octopus ignores a key it does not know, so a misspelled one narrows the
# token without an error.
#
# Naming an `azure_environment` means the endpoints of that cloud, because Octopus
# keeps an account that names one as an isolated environment and refuses it
# without both base URIs:
#
#   Active Directory Endpoint Base Uri can't be empty if an isolated Azure
#   Environment was selected
resource "octopusdeploy_platform_hub_azure_oidc_account" "example" {
  name            = "Platform Hub Azure OIDC account"
  description     = "Reaches Azure without storing a client secret"
  subscription_id = "00000000-0000-0000-0000-000000000000"
  application_id  = "11111111-1111-1111-1111-111111111111"
  tenant_id       = "22222222-2222-2222-2222-222222222222"
  audience        = "api://AzureADTokenExchange"

  execution_subject_keys    = ["space", "project"]
  health_subject_keys       = ["space", "target", "type"]
  account_test_subject_keys = ["space", "type"]

  azure_environment            = "AzureCloud"
  authentication_endpoint      = "https://login.microsoftonline.com/"
  resource_management_endpoint = "https://management.azure.com/"
}
