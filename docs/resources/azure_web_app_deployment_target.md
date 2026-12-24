---
page_title: "octopusdeploy_azure_web_app_deployment_target Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages Azure web app deployment targets in Octopus Deploy. A target name must be unique in the space and at most 200 characters - Octopus refuses a duplicate with A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments. - and environments and roles must each name at least one item. Only an Azure service principal account or an Azure OpenID Connect account can back the target. Octopus keeps a target's roles, environments and tenants in relational tables and answers them in an order of its own (a plain read returns roles alphabetically ignoring case, and the ids numerically), while the create and modify responses echo the order that was sent, so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. tenant_tags keeps the order it is given. A target that names tenants or tenant tags cannot be Untenanted - Octopus keeps the mode it already holds (Tenanted when the target was Untenanted, otherwise that existing mode) and reports nothing, so such a configuration never converges - while Tenanted with neither is refused. Octopus health-checks a new target within seconds, so health_status and status_summary report a failed check until a real web app answers, and status stays empty.
---

# octopusdeploy_azure_web_app_deployment_target (Resource)

This resource manages Azure web app deployment targets in Octopus Deploy. A target name must be unique in the space and at most 200 characters - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - and `environments` and `roles` must each name at least one item. Only an Azure service principal account or an Azure OpenID Connect account can back the target. Octopus keeps a target's `roles`, `environments` and `tenants` in relational tables and answers them in an order of its own (a plain read returns `roles` alphabetically ignoring case, and the ids numerically), while the create and modify responses echo the order that was sent, so write each list in the order Octopus reports it: a configuration that lists them any other way shows that attribute in every plan and never reaches an empty plan. `tenant_tags` keeps the order it is given. A target that names tenants or tenant tags cannot be `Untenanted` - Octopus keeps the mode it already holds (`Tenanted` when the target was `Untenanted`, otherwise that existing mode) and reports nothing, so such a configuration never converges - while `Tenanted` with neither is refused. Octopus health-checks a new target within seconds, so `health_status` and `status_summary` report a failed check until a real web app answers, and `status` stays empty.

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
```
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `account_id` (String) The ID of the Azure account used to connect to the web app. Only an Azure service principal account or an Azure OpenID Connect account can back this target - any other type is refused with `The account type '…' isn't supported for this endpoint. Supported account types are: 'AzureServicePrincipal', 'AzureOidc'`. An ID that Octopus does not hold is refused with `Resource is not found or it doesn't exist in the current space context.`, and an empty value with `'Account' must not be empty.` Octopus does not contact Azure while the target is saved, and switching between the two account types updates the target in place.
- `environments` (List of String) A list of environment IDs associated with this resource.
- `name` (String) The name of this resource.
- `resource_group_name` (String) The Azure resource group holding the web app. Octopus requires it (`'Resource Group' must not be empty.`) and trims it as it saves it, so a padded value is stored without its spaces and never reaches an empty plan. Nothing checks that the group exists - a wrong name only fails when a step runs. A step gets this as `Octopus.Action.Azure.ResourceGroupName`.
- `roles` (List of String)
- `web_app_name` (String) The name of the Azure web app. Octopus requires it (`'Web App' must not be empty.`) and trims it as it saves it, so a padded value is stored without its spaces and never reaches an empty plan. Nothing checks that the web app exists - a wrong name only fails when a step runs. A step gets this as `Octopus.Action.Azure.WebAppName`, and it is also how Octopus labels the target.

### Optional

- `endpoint` (Block List) The endpoint as Octopus reports it. This resource reads and writes the endpoint through the flat attributes above - `account_id`, `resource_group_name`, `web_app_name` and `web_app_slot_name` - and ignores anything written here: `communication_style = "AzureWebApp"` is accepted while planning, but the values in the block are never sent to Octopus, so the block shows in every later plan. Set the flat attributes instead. An Azure web app endpoint also carries a default worker pool, which this resource does not expose: a target that has one imported by an API client keeps it while its plan is empty, but any update through this provider clears it. (see [below for nested schema](#nestedblock--endpoint))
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
- `web_app_slot_name` (String) The deployment slot of the web app, for example `staging`; omit it to deploy to the production slot. Octopus trims it as it saves it, so a padded value never reaches an empty plan. Unlike the Computed attributes of this resource, removing it from the configuration or setting it to `""` clears the stored slot. A step gets it as `Octopus.Action.Azure.WebAppSlot`.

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
terraform import [options] octopusdeploy_azure_web_app_deployment_target.<name> <machine-id>
```
