---
page_title: "octopusdeploy_azure_service_fabric_cluster_deployment_target Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages Azure Service Fabric cluster deployment targets in Octopus Deploy. A target name is unique within the space - Octopus refuses a duplicate with A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments. - and both environments and roles must name at least one thing. Octopus keeps a target's roles and environments in relational tables rather than in the target document: it answers roles alphabetically ignoring case, whatever order was sent, and answers the environment ids by number after a create but in the order a later update sent them. Write each of those lists in the order Octopus reports it - roles alphabetically, environment ids by number - because a configuration written any other way leaves that attribute in every plan, and roles written out of that order never reach an empty plan at all. A role name that differs only in case from a role another target in the space already uses is refused with The instance of entity type 'TargetTag' cannot be tracked ..., because roles are space-wide tags. security_mode decides which credentials Octopus requires: none for Unsecure, which is the value when it is omitted, a thumbprint plus a client certificate variable for SecureClientCertificate, and the UserCredential type with a username and a password for SecureAzureAD. Octopus health-checks a target as soon as it is added, so health_status, status_summary and has_latest_calamari change shortly after the apply that creates it. The endpoint block listed below is a legacy compatibility block that this resource ignores, and writing it fails while planning because AzureServiceFabricCluster is not one of the accepted communication_style values.
---

# octopusdeploy_azure_service_fabric_cluster_deployment_target (Resource)

This resource manages Azure Service Fabric cluster deployment targets in Octopus Deploy. A target name is unique within the space - Octopus refuses a duplicate with `A deployment target with this name already exists. Please choose a different name. To add the same target to multiple environments, edit the machine details and select additional environments.` - and both `environments` and `roles` must name at least one thing. Octopus keeps a target's `roles` and `environments` in relational tables rather than in the target document: it answers `roles` alphabetically ignoring case, whatever order was sent, and answers the environment ids by number after a create but in the order a later update sent them. Write each of those lists in the order Octopus reports it - `roles` alphabetically, environment ids by number - because a configuration written any other way leaves that attribute in every plan, and roles written out of that order never reach an empty plan at all. A role name that differs only in case from a role another target in the space already uses is refused with `The instance of entity type 'TargetTag' cannot be tracked ...`, because roles are space-wide tags. `security_mode` decides which credentials Octopus requires: none for `Unsecure`, which is the value when it is omitted, a thumbprint plus a client certificate variable for `SecureClientCertificate`, and the `UserCredential` type with a username and a password for `SecureAzureAD`. Octopus health-checks a target as soon as it is added, so `health_status`, `status_summary` and `has_latest_calamari` change shortly after the apply that creates it. The `endpoint` block listed below is a legacy compatibility block that this resource ignores, and writing it fails while planning because `AzureServiceFabricCluster` is not one of the accepted `communication_style` values.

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

resource "octopusdeploy_environment" "service_fabric_example" {
  name        = "Service Fabric target environment (OK to delete)"
  description = "Environment used by the Azure Service Fabric cluster deployment target examples"
}

# A target name is unique within the space. Octopus answers a target's roles
# alphabetically ignoring case whatever order they are written in, and its
# environment ids by number as the target is created, so write those two lists
# in the order Octopus reports them - roles written any other way leave the plan
# permanently non-empty, and a role name differing only in case from one that
# another target in the space already uses is refused outright.
# Octopus health-checks a target as soon as it is added, so health_status,
# status_summary and has_latest_calamari change shortly after this apply.
#
# security_mode decides which of the credentials below Octopus insists on:
# Unsecure needs none, SecureClientCertificate needs
# server_certificate_thumbprint plus client_certificate_variable, and
# SecureAzureAD needs aad_credential_type = "UserCredential" with both the
# username and the password. A thumbprint is required for either secure mode.
resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "example" {
  certificate_store_location        = "LocalMachine" # Octopus hands a step LocalMachine when this is empty
  certificate_store_name            = "My"           # and the store named My
  client_certificate_variable       = "Service Fabric client certificate"
  connection_endpoint               = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  name                              = "Azure Service Fabric Cluster Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  security_mode                     = "SecureClientCertificate"
  server_certificate_thumbprint     = "9f2b0c1d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b"
  tenanted_deployment_participation = "Untenanted"
}

# An unsecured cluster needs no credential at all, and omitting security_mode
# selects Unsecure.
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "unsecure" {
#   connection_endpoint               = "tcp://onpremcluster.example.local:19000"
#   environments                      = [octopusdeploy_environment.service_fabric_example.id]
#   name                              = "Unsecured Azure Service Fabric Cluster Target (OK to Delete)"
#   roles                             = ["Development Team"]
#   security_mode                     = "Unsecure"
#   tenanted_deployment_participation = "Untenanted"
# }

# Azure AD sign-in. Octopus refuses the ClientCredential type here with
# 'Azure AD Credential Type' must be equal to 'UserCredential'., and refuses
# SecureAzureAD without both a username and a password. The password is
# write-only: Octopus never returns it, so an import cannot read it and
# removing it from the configuration only produces an update that Octopus
# refuses. Octopus trims the name, the endpoint, the thumbprint and the
# certificate settings as it saves them, which leaves a padded value in every
# plan rather than reporting an error.
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "azure_ad" {
#   aad_credential_type               = "UserCredential"
#   aad_user_credential_password      = "service-fabric-password" # read this from a secure store
#   aad_user_credential_username      = "deploy@example.onmicrosoft.com"
#   connection_endpoint               = "https://examplecluster.eastus2.azurefd.net:19000"
#   environments                      = [octopusdeploy_environment.service_fabric_example.id]
#   name                              = "Azure Service Fabric Cluster Target Using Azure AD (OK to Delete)"
#   roles                             = ["Development Team"]
#   security_mode                     = "SecureAzureAD"
#   server_certificate_thumbprint     = "0a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3"
#   tenanted_deployment_participation = "Untenanted"
# }
```
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `connection_endpoint` (String) The cluster endpoint, for example `tcp://examplecluster.eastus.cloudapp.azure.com:19000`. Octopus requires it (`'Connection Endpoint' must not be empty.`) but checks nothing else about it - text that is not a URI is stored as given - and it is trimmed as it is saved, so a padded value never reaches an empty plan.
- `environments` (List of String) A list of environment IDs associated with this resource.
- `name` (String) The name of this resource.
- `roles` (List of String)

### Optional

- `aad_client_credential_secret` (String, Sensitive) The client credential secret used when `aad_credential_type` is `ClientCredential`. Octopus stores this on the endpoint as plain text and answers it from a read, so it lands in state and an import picks it up. The data sources leave it empty, because Terraform can't mask one value of their results. Octopus trims it as it saves it.
- `aad_credential_type` (String) How the target signs in to a secure cluster: `ClientCredential` or `UserCredential`. Omitting it selects `ClientCredential`, and any other value is refused while the request is deserialized. `security_mode = "SecureAzureAD"` requires `UserCredential` - Octopus refuses the other value with `'Azure AD Credential Type' must be equal to 'UserCredential'.`
- `aad_user_credential_password` (String, Sensitive) The password for `aad_user_credential_username`, required when `security_mode` is `SecureAzureAD` - Octopus refuses a secure Azure AD target without it (`'Azure AD User Credential Password' must not be empty.`). Octopus never returns it, so an import cannot read it, and removing it from the configuration leaves the stored value in place because the next update is refused.
- `aad_user_credential_username` (String) The username used to sign in to a secure cluster, required when `security_mode` is `SecureAzureAD` (`'Azure AD User Credential Username' must not be empty.`). Octopus trims it as it saves it, so a padded value never reaches an empty plan.
- `certificate_store_location` (String) Where a step looks for the client certificate on the machine running the step, for example `LocalMachine`. Octopus checks nothing - any value round-trips - and hands `LocalMachine` to a step when this is empty.
- `certificate_store_name` (String) The named certificate store on the machine running the step, for example `My`. Octopus checks nothing - any value round-trips - and hands `My` to a step when this is empty.
- `client_certificate_variable` (String) The name of the Octopus variable holding the client certificate used to connect, required when `security_mode` is `SecureClientCertificate` (`'Client Cert Variable' must not be empty.`). Nothing checks that the variable exists while the target is saved - it is resolved when a step runs. Octopus trims it as it saves it.
- `endpoint` (Block List) (see [below for nested schema](#nestedblock--endpoint))
- `health_status` (String, Deprecated) Represents the health status of this deployment target. Valid health statuses are `HasWarnings`, `Healthy`, `Unavailable`, `Unhealthy`, or `Unknown`.
- `id` (String) The unique ID for this resource.
- `is_disabled` (Boolean)
- `machine_policy_id` (String)
- `operating_system` (String, Deprecated)
- `security_mode` (String) How the target connects: `Unsecure`, `SecureClientCertificate` or `SecureAzureAD`; anything else is refused while the request is deserialized. Omitting it selects `Unsecure`. This decides which other attributes Octopus requires: a thumbprint for either secure mode, a client certificate variable for `SecureClientCertificate`, and the `UserCredential` type with a username and password for `SecureAzureAD`.
- `server_certificate_thumbprint` (String) The thumbprint Octopus expects from the cluster, required whenever `security_mode` is not `Unsecure` (`'Server Cert Thumbprint' must not be empty.`). Nothing checks that it is hexadecimal or that it matches the cluster. Octopus trims it as it saves it.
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
# The import ID is the target's own machine ID (Machines-n), and the target is
# looked for in the space the provider is configured for, so a target held in
# another space cannot be imported from here.
# Import reads back everything Octopus reports about the target except
# aad_user_credential_password, which Octopus never returns. Note that
# aad_client_credential_secret is the opposite: Octopus stores it as plain text
# and answers it from a read, so an import brings it into state. Plans mask it.
# Write roles and environments in the order Octopus reports them - roles
# alphabetically ignoring case, environment ids by number - and the first plan
# after an import is empty.
terraform import [options] octopusdeploy_azure_service_fabric_cluster_deployment_target.<name> <machine-id>
```
