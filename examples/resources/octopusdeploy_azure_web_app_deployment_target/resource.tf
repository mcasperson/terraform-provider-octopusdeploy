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
  name        = "Azure web app target environment (OK to delete)"
  description = "Environment used by the Azure Web App deployment target example"
}

# Only an Azure service principal account or an Azure OpenID Connect account can
# back an Azure web app target. Octopus does not contact Azure while the target
# is saved, so placeholder identifiers only fail in a health check or a deployment.
resource "octopusdeploy_azure_service_principal" "web_app_example" {
  application_id  = "00000000-0000-0000-0000-000000000000"
  name            = "Azure web app target account (OK to delete)"
  password        = "###########" # required; get from secure environment/store
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

# Without web_app_slot_name, deployments go to the production slot of the web app.
# health_status reports "Unhealthy" for this example, because the web app does not exist.
resource "octopusdeploy_azure_web_app_deployment_target" "example" {
  account_id                        = octopusdeploy_azure_service_principal.web_app_example.id
  environments                      = [octopusdeploy_environment.web_app_example.id]
  name                              = "Azure Web App Deployment Target (OK to Delete)"
  resource_group_name               = "example-resource-group"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
  web_app_name                      = "example-web-app"
  web_app_slot_name                 = "staging"
}
