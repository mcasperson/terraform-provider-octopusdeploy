---
page_title: "octopusdeploy_azure_cloud_service_deployment_target Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages Azure cloud service deployment targets in Octopus Deploy.
  Octopus Deploy has retired Azure cloud service deployment targets. A current server no longer registers the AzureCloudService endpoint type and refuses the create outright; measured on 2027.1.1061, which answers Unable to determine type to deserialize. CommunicationStyle `AzureCloudService` does not map to a known type. Valid values: AwsEcsCluster, Kubernetes, AzureServiceFabricCluster, AzureWebApp, None, KubernetesTentacle, TentaclePassive, OfflineDrop, TentacleActive, Ssh, StepPackage. Nothing re-enables the type: the azure_cloud_service_legacy_mode field of octopusdeploy_deprecations_configuration is absent where the deprecations configuration feature is off (the API answers 404) and no server code reads it when building the endpoint registry, so this resource works only against a server that still supports the type. The Azure target types a current server accepts are AzureWebApp, AzureServiceFabricCluster and AwsEcsCluster.
---

# octopusdeploy_azure_cloud_service_deployment_target (Resource)

This resource manages Azure cloud service deployment targets in Octopus Deploy.

Octopus Deploy has retired Azure cloud service deployment targets. A current server no longer registers the `AzureCloudService` endpoint type and refuses the create outright; measured on 2027.1.1061, which answers ``Unable to determine type to deserialize. CommunicationStyle `AzureCloudService` does not map to a known type. Valid values: AwsEcsCluster, Kubernetes, AzureServiceFabricCluster, AzureWebApp, None, KubernetesTentacle, TentaclePassive, OfflineDrop, TentacleActive, Ssh, StepPackage``. Nothing re-enables the type: the `azure_cloud_service_legacy_mode` field of `octopusdeploy_deprecations_configuration` is absent where the deprecations configuration feature is off (the API answers 404) and no server code reads it when building the endpoint registry, so this resource works only against a server that still supports the type. The Azure target types a current server accepts are `AzureWebApp`, `AzureServiceFabricCluster` and `AwsEcsCluster`.

## Example Usage

```terraform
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
```
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `account_id` (String) The ID of the Azure account that Octopus uses to access the cloud service.
- `cloud_service_name` (String) The name of the Azure cloud service this target deploys to.
- `environments` (List of String) A list of environment IDs associated with this resource.
- `name` (String) The name of this resource.
- `roles` (List of String)
- `storage_account_name` (String) The name of the Azure storage account that holds the cloud service deployment.

### Optional

- `default_worker_pool_id` (String) The ID of the worker pool that runs steps against this target.
- `endpoint` (Block List) (see [below for nested schema](#nestedblock--endpoint))
- `health_status` (String, Deprecated) Represents the health status of this deployment target. Valid health statuses are `HasWarnings`, `Healthy`, `Unavailable`, `Unhealthy`, or `Unknown`.
- `id` (String) The unique ID for this resource.
- `is_disabled` (Boolean)
- `machine_policy_id` (String)
- `operating_system` (String, Deprecated)
- `shell_name` (String, Deprecated)
- `shell_version` (String, Deprecated)
- `slot` (String) The name of the cloud service deployment slot to deploy to.
- `space_id` (String) The space ID associated with this resource.
- `status` (String, Deprecated) The status of this resource. Valid statuses are `CalamariNeedsUpgrade`, `Disabled`, `NeedsUpgrade`, `Offline`, `Online`, or `Unknown`.
- `status_summary` (String, Deprecated) A summary elaborating on the status of this resource.
- `swap_if_possible` (Boolean) Whether the deployment may be swapped between slots.
- `tenant_tags` (List of String) A list of tenant tags associated with this resource.
- `tenanted_deployment_participation` (String) The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`.
- `tenants` (List of String) A list of tenant IDs associated with this resource.
- `thumbprint` (String, Deprecated)
- `uri` (String, Deprecated)
- `use_current_instance_count` (Boolean) Whether the instance count the deployment already has is retained.

### Read-Only

- `has_latest_calamari` (Boolean)
- `is_in_process` (Boolean)

<a id="nestedblock--endpoint"></a>
### Nested Schema for `endpoint`

Required:

- `communication_style` (String)

Optional:

- `aad_client_credential_secret` (String, Sensitive)
- `aad_credential_type` (String)
- `aad_user_credential_username` (String)
- `account_id` (String)
- `applications_directory` (String)
- `authentication` (Block Set, Max: 1) (see [below for nested schema](#nestedblock--endpoint--authentication))
- `certificate_signature_algorithm` (String)
- `certificate_store_location` (String)
- `certificate_store_name` (String)
- `client_certificate_variable` (String)
- `cloud_service_name` (String)
- `cluster_certificate` (String)
- `cluster_certificate_path` (String)
- `cluster_url` (String)
- `connection_endpoint` (String)
- `container` (Block List) (see [below for nested schema](#nestedblock--endpoint--container))
- `container_options` (String)
- `default_worker_pool_id` (String)
- `destination` (Block List) (see [below for nested schema](#nestedblock--endpoint--destination))
- `dot_net_core_platform` (String)
- `fingerprint` (String)
- `host` (String)
- `id` (String) The unique ID for this resource.
- `namespace` (String)
- `port` (Number)
- `proxy_id` (String)
- `resource_group_name` (String)
- `running_in_container` (Boolean)
- `security_mode` (String)
- `server_certificate_thumbprint` (String)
- `skip_tls_verification` (Boolean)
- `slot` (String)
- `storage_account_name` (String)
- `swap_if_possible` (Boolean)
- `tentacle_version_details` (Block List) (see [below for nested schema](#nestedblock--endpoint--tentacle_version_details))
- `thumbprint` (String)
- `uri` (String)
- `use_current_instance_count` (Boolean)
- `web_app_name` (String)
- `web_app_slot_name` (String)
- `working_directory` (String)

<a id="nestedblock--endpoint--authentication"></a>
### Nested Schema for `endpoint.authentication`

Optional:

- `account_id` (String)
- `admin_login` (String)
- `assume_role` (Boolean)
- `assume_role_external_id` (String)
- `assume_role_session_duration` (Number)
- `assumed_role_arn` (String)
- `assumed_role_session` (String)
- `authentication_type` (String)
- `client_certificate` (String)
- `cluster_name` (String)
- `cluster_resource_group` (String)
- `impersonate_service_account` (Boolean)
- `project` (String)
- `region` (String)
- `service_account_emails` (String)
- `token_path` (String)
- `use_instance_role` (Boolean)
- `use_vm_service_account` (Boolean)
- `zone` (String)


<a id="nestedblock--endpoint--container"></a>
### Nested Schema for `endpoint.container`

Optional:

- `dockerfile` (String)
- `feed_id` (String)
- `git_url` (String)
- `image` (String)


<a id="nestedblock--endpoint--destination"></a>
### Nested Schema for `endpoint.destination`

Optional:

- `destination_type` (String)
- `drop_folder_path` (String)


<a id="nestedblock--endpoint--tentacle_version_details"></a>
### Nested Schema for `endpoint.tentacle_version_details`

Optional:

- `upgrade_locked` (Boolean)
- `upgrade_required` (Boolean)
- `upgrade_suggested` (Boolean)
- `version` (String)

## Import

Import is supported using the following syntax:

```shell
# Importing needs a target that Octopus already holds, which means a server that
# still registers the AzureCloudService endpoint type - a current server refuses the
# create, so there is nothing to import.
terraform import [options] octopusdeploy_azure_cloud_service_deployment_target.<name> <machine-id>
```
