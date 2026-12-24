---
page_title: "octopusdeploy_cloud_region_deployment_target Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages cloud region deployment targets in Octopus Deploy. A cloud region target is a virtual target standing for a region rather than a machine: Octopus never health-checks one (health_status is Healthy and has_latest_calamari and is_in_process are both true although nothing ever connects to it), it contributes no variables, package steps are skipped against it, and it is exempt from the licensed target count. It has no endpoint settings of its own beyond default_worker_pool_id, and no account can be attached - Octopus drops any account named on the endpoint. The endpoint block cannot be used here: communication_style = "CloudRegion" is refused while planning because the block validates against a list of styles that omits it (Octopus itself stores a cloud region target with communication style None), and a block naming None is never sent, which leaves that block in every later plan. A target name must be unique in the space - Octopus refuses a duplicate with A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments. - is capped at 200 characters (Display name length cannot be larger than 200.), may never be all, and is trimmed as Octopus stores it, so a padded name sits in every plan silently. Octopus keeps roles, environments and tenants in relational tables and answers them in an order of its own - roles alphabetically ignoring case, and the ids by number from the create and from every read of a target that has never been modified, but in the order the last update sent once one has run - so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. tenant_tags keeps the order it is given. A role differing from one already used in the space only in capitalisation is answered with the spelling the space holds first - and can be refused outright with the TargetTag tracking failure - so a differently-cased role never converges. machine_policy_id must name a policy in the space, otherwise the write is refused with Resource is not found or it doesn't exist in the current space context., but Octopus keeps the stored policy for a write that names none, so removing the attribute from the configuration does not clear it; removing default_worker_pool_id does clear the pool, and omitting is_disabled re-enables the target. Naming tenants or tenant tags while asking for Untenanted is answered with Tenanted and never converges, while Tenanted naming neither is refused with You must associate this item with tenants to use Tenanted deployment mode.
---

# octopusdeploy_cloud_region_deployment_target (Resource)

This resource manages cloud region deployment targets in Octopus Deploy. A cloud region target is a virtual target standing for a region rather than a machine: Octopus never health-checks one (`health_status` is `Healthy` and `has_latest_calamari` and `is_in_process` are both true although nothing ever connects to it), it contributes no variables, package steps are skipped against it, and it is exempt from the licensed target count. It has no endpoint settings of its own beyond `default_worker_pool_id`, and no account can be attached - Octopus drops any account named on the endpoint. The `endpoint` block cannot be used here: `communication_style = "CloudRegion"` is refused while planning because the block validates against a list of styles that omits it (Octopus itself stores a cloud region target with communication style `None`), and a block naming `None` is never sent, which leaves that block in every later plan. A target name must be unique in the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - is capped at 200 characters (`Display name length cannot be larger than 200.`), may never be `all`, and is trimmed as Octopus stores it, so a padded name sits in every plan silently. Octopus keeps `roles`, `environments` and `tenants` in relational tables and answers them in an order of its own - `roles` alphabetically ignoring case, and the ids by number from the create and from every read of a target that has never been modified, but in the order the last update sent once one has run - so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. `tenant_tags` keeps the order it is given. A role differing from one already used in the space only in capitalisation is answered with the spelling the space holds first - and can be refused outright with the `TargetTag` tracking failure - so a differently-cased role never converges. `machine_policy_id` must name a policy in the space, otherwise the write is refused with `Resource is not found or it doesn't exist in the current space context.`, but Octopus keeps the stored policy for a write that names none, so removing the attribute from the configuration does not clear it; removing `default_worker_pool_id` does clear the pool, and omitting `is_disabled` re-enables the target. Naming tenants or tenant tags while asking for `Untenanted` is answered with `Tenanted` and never converges, while `Tenanted` naming neither is refused with `You must associate this item with tenants to use Tenanted deployment mode.`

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

resource "octopusdeploy_environment" "cloud_region_example" {
  name        = "Cloud region target environment (OK to delete)"
  description = "Environment used by the cloud region deployment target example"
}

# A cloud region target is a virtual target standing for a region rather than a
# machine: Octopus never health-checks it (health_status stays Healthy and
# is_in_process and has_latest_calamari are true although nothing connects), it
# contributes no variables, and package steps are skipped against it. Its steps
# run on a worker, so the worker pool below is what actually executes them.
resource "octopusdeploy_static_worker_pool" "cloud_region_example" {
  name        = "Cloud region target worker pool (OK to delete)"
  description = "Worker pool that runs steps against the cloud region deployment target"
}

# machine_policy_id must name a policy that exists in the space - an unknown id
# is refused with "Resource is not found or it doesn't exist in the current
# space context." - but Octopus keeps the stored policy for a later write that
# names none, so removing the attribute does not clear it. Removing
# default_worker_pool_id does clear the pool.
resource "octopusdeploy_machine_policy" "cloud_region_example" {
  name = "Cloud region target machine policy (OK to delete)"
}

# A target name is unique in the space, capped at 200 characters, never "all",
# and is trimmed as Octopus stores it, so do not pad it. Octopus keeps roles in a
# relational table and answers them alphabetically ignoring case, so list them
# the way Octopus reports them; any other order leaves roles in every plan.
# The endpoint block cannot be used here: it rejects communication_style
# "CloudRegion" (Octopus stores these targets with communication style "None"),
# and a block naming "None" is never sent, which leaves it in every later plan.
# No account can be attached either - Octopus drops any account named on the
# endpoint - and naming tenants or tenant tags while asking for "Untenanted" is
# answered with "Tenanted", which never converges.
resource "octopusdeploy_cloud_region_deployment_target" "example" {
  default_worker_pool_id            = octopusdeploy_static_worker_pool.cloud_region_example.id
  environments                      = [octopusdeploy_environment.cloud_region_example.id]
  machine_policy_id                 = octopusdeploy_machine_policy.cloud_region_example.id
  name                              = "Cloud Region Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
}
```
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `environments` (List of String) A list of environment IDs associated with this resource.
- `name` (String) The name of this resource.
- `roles` (List of String)

### Optional

- `default_worker_pool_id` (String) The ID of the worker pool that steps running against this deployment target are executed on. Octopus does not check that the pool exists - an id naming no pool is stored as given - and unlike `machine_policy_id` it is not kept across a write that names none, so removing this attribute clears the pool. A cloud region target runs its steps on a worker, so this is the only endpoint setting the resource carries.
- `endpoint` (Block List) (see [below for nested schema](#nestedblock--endpoint))
- `health_status` (String, Deprecated) Represents the health status of this deployment target. Valid health statuses are `HasWarnings`, `Healthy`, `Unavailable`, `Unhealthy`, or `Unknown`.
- `id` (String) The unique ID for this resource.
- `is_disabled` (Boolean)
- `machine_policy_id` (String)
- `operating_system` (String, Deprecated)
- `shell_name` (String, Deprecated)
- `shell_version` (String, Deprecated)
- `space_id` (String) The space ID associated with this resource.
- `status` (String, Deprecated) The status of this resource. Valid statuses are `CalamariNeedsUpgrade`, `Disabled`, `NeedsUpgrade`, `Offline`, `Online`, or `Unknown`.
- `status_summary` (String, Deprecated) A summary elaborating on the status of this resource.
- `tenant_tags` (List of String) A list of tenant tags associated with this resource.
- `tenanted_deployment_participation` (String) The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`.
- `tenants` (List of String) A list of tenant IDs associated with this resource.
- `thumbprint` (String, Deprecated)
- `uri` (String, Deprecated)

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
terraform import [options] octopusdeploy_cloud_region_deployment_target.<name> <machine-id>
```
