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

resource "octopusdeploy_environment" "web_app_example" {
  name        = "Web app data source environment (OK to delete)"
  description = "Environment used by the Azure web app deployment targets data source example"
}

# Only an Azure service principal account or an Azure OpenID Connect account can
# back an Azure web app target. Octopus does not contact Azure while the target
# is saved, so placeholder identifiers store and only fail when a step runs.
resource "octopusdeploy_azure_service_principal" "web_app_example" {
  application_id  = "00000000-0000-0000-0000-000000000000"
  name            = "Azure web app data source account (OK to delete)"
  password        = "###########" # required; get from secure environment/store
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

# The target is created so the data source has a record to return. Its ID is
# used as the filter, which also makes the data source wait for the target.
resource "octopusdeploy_azure_web_app_deployment_target" "web_app_example" {
  account_id                        = octopusdeploy_azure_service_principal.web_app_example.id
  environments                      = [octopusdeploy_environment.web_app_example.id]
  name                              = "Azure Web App Data Source Target (OK to Delete)"
  resource_group_name               = "example-resource-group"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
  web_app_name                      = "example-web-app"
  web_app_slot_name                 = "staging"
}

data "octopusdeploy_azure_web_app_deployment_targets" "example" {
  ids          = [octopusdeploy_azure_web_app_deployment_target.web_app_example.id]
  partial_name = "Data Source Target"
  skip         = 0
  take         = 100
}

output "azure_web_app_deployment_target_names" {
  description = "The names of the Azure web app deployment targets that match the filter"
  value       = [for target in data.octopusdeploy_azure_web_app_deployment_targets.example.azure_web_app_deployment_targets : target.name]
}
