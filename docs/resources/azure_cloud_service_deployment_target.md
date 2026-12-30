---
page_title: "octopusdeploy_azure_cloud_service_deployment_target Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages Azure cloud service deployment targets in Octopus Deploy.
  ~> Retired. Microsoft has retired Azure Cloud Services, so do not use this resource for new targets. Octopus Deploy 2024.4.4851 and later refuses to create these targets, and the provider reports that while planning. That includes every replacement, because the existing target would be deleted and could not be created again.
  Octopus Deploy 2026.2.4271 removed the type. The upgrade turns every existing target into a cloud region. The provider then gives a warning, and this resource can only delete the target. To keep the target, import it as octopusdeploy_cloud_region_deployment_target, and take this resource out of the state with a removed block or with terraform state rm:
  
  removed {
    from = octopusdeploy_azure_cloud_service_deployment_target.example
    lifecycle {
      destroy = false
    }
  }
  
  import {
    to = octopusdeploy_cloud_region_deployment_target.example
    id = "Machines-123"
  }
  
  Only removing the resource from the configuration deletes the target in Octopus. azure_cloud_service_legacy_mode of octopusdeploy_deprecations_configuration does not bring the type back.
  What the configuration leaves out of is_disabled, machine_policy_id, tenants, tenant_tags and tenanted_deployment_participation stays as it is in Octopus. Every other attribute that is left out is cleared by the next update. Import takes the ID of the target (Machines-123), or <space-id>:<machine-id> for a target outside the space of the provider.
---

# octopusdeploy_azure_cloud_service_deployment_target (Resource)

This resource manages Azure cloud service deployment targets in Octopus Deploy.

~> **Retired.** Microsoft has retired Azure Cloud Services, so do not use this resource for new targets. Octopus Deploy 2024.4.4851 and later refuses to create these targets, and the provider reports that while planning. That includes every replacement, because the existing target would be deleted and could not be created again.

Octopus Deploy 2026.2.4271 removed the type. The upgrade turns every existing target into a cloud region. The provider then gives a warning, and this resource can only delete the target. To keep the target, import it as `octopusdeploy_cloud_region_deployment_target`, and take this resource out of the state with a `removed` block or with `terraform state rm`:

```terraform
removed {
  from = octopusdeploy_azure_cloud_service_deployment_target.example
  lifecycle {
    destroy = false
  }
}

import {
  to = octopusdeploy_cloud_region_deployment_target.example
  id = "Machines-123"
}
```

Only removing the resource from the configuration deletes the target in Octopus. `azure_cloud_service_legacy_mode` of `octopusdeploy_deprecations_configuration` does not bring the type back.

What the configuration leaves out of `is_disabled`, `machine_policy_id`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stays as it is in Octopus. Every other attribute that is left out is cleared by the next update. Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.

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
```
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `account_id` (String) The ID of the Azure subscription account (`octopusdeploy_azure_subscription_account`) that Octopus uses to access the cloud service. No other type of account can be used.
- `cloud_service_name` (String) The name of the Azure cloud service this target deploys to.
- `environments` (List of String) The IDs of the environments the target belongs to. At least one is required. The order is not significant.
- `name` (String) The name of this resource.
- `roles` (List of String) The roles (target tags) of the target. At least one is required. The order is not significant. Octopus ignores case and keeps the spelling that another target of the space already uses.
- `storage_account_name` (String) The name of the Azure storage account that holds the cloud service deployment.

### Optional

- `default_worker_pool_id` (String) The ID of the worker pool that runs steps against this target. Octopus does not check that the pool exists, so the provider gives a warning when it does not find it. Removing the attribute clears the pool.
- `endpoint` (Block List, Deprecated) (see [below for nested schema](#nestedblock--endpoint))
- `health_status` (String, Deprecated) Represents the health status of this deployment target. Valid health statuses are `HasWarnings`, `Healthy`, `Unavailable`, `Unhealthy`, or `Unknown`.
- `id` (String) The unique ID for this resource.
- `is_disabled` (Boolean) Whether the target is disabled, so that no deployment uses it. When this is left out, a new target is enabled and an existing one stays as it is in Octopus, so removing `is_disabled = true` does not enable the target. Set it to `false` for that.
- `machine_policy_id` (String) The ID of the machine policy of the target. When this is left out or empty, the policy that Octopus holds stays.
- `operating_system` (String, Deprecated)
- `shell_name` (String, Deprecated)
- `shell_version` (String, Deprecated)
- `slot` (String) The deployment slot to deploy to, `Staging` or `Production`. Octopus stores any text.
- `space_id` (String) The ID of the space of the target. A new value replaces the target. This is refused when Octopus holds `tenants`, `tenant_tags` or `is_disabled` that the configuration does not name, because the new target would not have them.
- `status` (String, Deprecated) The status of this resource. Valid statuses are `CalamariNeedsUpgrade`, `Disabled`, `NeedsUpgrade`, `Offline`, `Online`, or `Unknown`.
- `status_summary` (String, Deprecated) A summary elaborating on the status of this resource.
- `swap_if_possible` (Boolean) Whether the deployment may be swapped between slots.
- `tenant_tags` (List of String) The canonical names of the tenant tags of the target, such as `Region/APAC`. When this is left out, the tags that Octopus holds stay. Use `[]` to remove them.
- `tenanted_deployment_participation` (String) Whether the target takes part in deployments with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes tenants and tags that the configuration does not name, and is refused together with ones that it names.
- `tenants` (List of String) The IDs of the tenants of the target. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. Without tenants and `tenant_tags`, a `Tenanted` target becomes `Untenanted`, and deployments without a tenant can use it, unless the mode is named. The order is not significant.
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

- `destination_type` (String) Where the packages go: `Artifact` for the artifact repository of the release, or `FileSystem` for a drop folder. Octopus reads this ignoring case, but answers the canonical spelling, so use it exactly.
- `drop_folder_path` (String) The folder that the packages are dropped into. It is required for `FileSystem`, and Octopus removes surrounding white space from it.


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
# Only a server before 2026.2.4271 holds targets of this kind. Newer servers turned them
# into cloud regions: import those as octopusdeploy_cloud_region_deployment_target.
terraform import [options] octopusdeploy_azure_cloud_service_deployment_target.<name> <machine-id>
terraform import [options] octopusdeploy_azure_cloud_service_deployment_target.<name> <space-id>:<machine-id>
```
