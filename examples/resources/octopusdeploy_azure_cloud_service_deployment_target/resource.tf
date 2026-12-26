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

# Microsoft has retired Azure Cloud Services. Octopus Deploy 2024.4.4851 and later cannot
# create this target, so this configuration can only be applied to an older server. Use
# another kind of target instead, such as octopusdeploy_azure_web_app_deployment_target.

resource "octopusdeploy_environment" "cloud_service_example" {
  name        = "Azure cloud service env (OK to delete)"
  description = "Environment used by the Azure Cloud Service deployment target example"
}

# Only an Azure subscription account can be used for a cloud service.
resource "octopusdeploy_azure_subscription_account" "cloud_service_example" {
  name            = "Azure cloud service (OK to delete)"
  subscription_id = "00000000-0000-0000-0000-000000000000"
}

resource "octopusdeploy_azure_cloud_service_deployment_target" "example" {
  account_id                        = octopusdeploy_azure_subscription_account.cloud_service_example.id
  cloud_service_name                = "example-cloud-service"
  environments                      = [octopusdeploy_environment.cloud_service_example.id]
  name                              = "Azure Cloud Service Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  storage_account_name              = "examplesa"
  tenanted_deployment_participation = "Untenanted"

  # Optional:
  #
  #   default_worker_pool_id     = "WorkerPools-1"
  #   slot                       = "Staging"
  #   swap_if_possible           = true
  #   use_current_instance_count = false
}
