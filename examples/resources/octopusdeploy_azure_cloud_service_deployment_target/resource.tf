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

# Azure cloud service deployment targets have been retired by Octopus Deploy. A
# current server no longer registers the AzureCloudService endpoint type, so the
# target is refused before anything else about it is validated - measured on
# 2027.1.1061, which answers:
#
#   Unable to determine type to deserialize. CommunicationStyle `AzureCloudService`
#   does not map to a known type. Valid values: AwsEcsCluster, Kubernetes,
#   AzureServiceFabricCluster, AzureWebApp, None, KubernetesTentacle, TentaclePassive,
#   OfflineDrop, TentacleActive, Ssh, StepPackage
#
# The azure_cloud_service_legacy_mode field of octopusdeploy_deprecations_configuration
# does not bring the type back. This snippet therefore applies only against a server
# that still supports the type; the environment and account it needs are supported on
# every server. The Azure target types a current server does accept are
# octopusdeploy_azure_web_app_deployment_target,
# octopusdeploy_azure_service_fabric_cluster_deployment_target and
# octopusdeploy_aws_ecs_cluster_deployment_target.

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

  # Optional, and only meaningful on a server that still accepts the endpoint type:
  #
  #   default_worker_pool_id     = "WorkerPools-1"
  #   slot                       = "Staging"
  #   swap_if_possible           = true
  #   use_current_instance_count = false
}
