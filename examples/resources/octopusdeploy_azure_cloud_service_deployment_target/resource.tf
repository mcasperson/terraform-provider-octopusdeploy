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

resource "octopusdeploy_environment" "cloud_service_example" {
  name        = "Azure cloud service env (OK to delete)"
  description = "Environment used by the Azure Cloud Service deployment target example"
}

resource "octopusdeploy_azure_service_principal" "cloud_service_example" {
  application_id  = "00000000-0000-0000-0000-000000000000"
  name            = "Azure cloud service target account (OK to delete)"
  password        = "###########" # required; get from secure environment/store
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

resource "octopusdeploy_azure_cloud_service_deployment_target" "example" {
  account_id                        = octopusdeploy_azure_service_principal.cloud_service_example.id
  cloud_service_name                = "example-cloud-service"
  environments                      = [octopusdeploy_environment.cloud_service_example.id]
  name                              = "Azure Cloud Service Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  storage_account_name              = "examplesa"
  tenanted_deployment_participation = "Untenanted"
}
