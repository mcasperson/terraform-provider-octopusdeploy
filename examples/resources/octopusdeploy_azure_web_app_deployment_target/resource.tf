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
# is saved, so placeholder identifiers store and only fail when a step runs.
resource "octopusdeploy_azure_service_principal" "web_app_example" {
  application_id  = "00000000-0000-0000-0000-000000000000"
  name            = "Azure web app target account (OK to delete)"
  password        = "###########" # required; get from secure environment/store
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

# A target name is unique within the space and at most 200 characters, and
# Octopus answers a target's roles in an order of its own - alphabetically,
# ignoring case - so list them the way Octopus reports them; any other order
# leaves roles in every plan. Octopus health-checks a new target within seconds,
# so health_status reports "Unhealthy" and status_summary a failed check until a
# real web app answers, which is expected for an example like this one.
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
