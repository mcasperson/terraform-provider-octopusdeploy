---
page_title: "octopusdeploy_azure_service_fabric_cluster_deployment_target Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages Azure Service Fabric cluster deployment targets in Octopus Deploy. A target name must be unique in the space.
  security_mode decides how Octopus connects to the cluster, and which credentials it needs:
  | `security_mode` | Required attributes |
  |---|---|
  | `Unsecure` (default) | none. Octopus does not check the certificate of the cluster, and the provider warns about credentials that are set but not used. |
  | `SecureClientCertificate` | `server_certificate_thumbprint` and `client_certificate_variable` |
  | `SecureAzureAD` | `server_certificate_thumbprint`, `aad_credential_type = "UserCredential"`, `aad_user_credential_username` and `aad_user_credential_password` |
  What the configuration leaves out stays as it is in Octopus, except aad_user_credential_password and aad_client_credential_secret, which are removed. A change of security_mode also clears the credentials that the new mode does not use, unless the configuration names them. Set a text to "" to clear it.
  Octopus checks the health of a target as soon as it is added, so health_status, status_summary and has_latest_calamari change shortly after the apply that creates it. Import takes the ID of the target (Machines-123), or <space-id>:<machine-id> for a target outside the space of the provider.
---

# octopusdeploy_azure_service_fabric_cluster_deployment_target (Resource)

This resource manages Azure Service Fabric cluster deployment targets in Octopus Deploy. A target name must be unique in the space.

`security_mode` decides how Octopus connects to the cluster, and which credentials it needs:

| `security_mode` | Required attributes |
|---|---|
| `Unsecure` (default) | none. Octopus does not check the certificate of the cluster, and the provider warns about credentials that are set but not used. |
| `SecureClientCertificate` | `server_certificate_thumbprint` and `client_certificate_variable` |
| `SecureAzureAD` | `server_certificate_thumbprint`, `aad_credential_type = "UserCredential"`, `aad_user_credential_username` and `aad_user_credential_password` |

What the configuration leaves out stays as it is in Octopus, except `aad_user_credential_password` and `aad_client_credential_secret`, which are removed. A change of `security_mode` also clears the credentials that the new mode does not use, unless the configuration names them. Set a text to `""` to clear it.

Octopus checks the health of a target as soon as it is added, so `health_status`, `status_summary` and `has_latest_calamari` change shortly after the apply that creates it. Import takes the ID of the target (`Machines-123`), or `<space-id>:<machine-id>` for a target outside the space of the provider.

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

# The certificate that Octopus shows to the cluster. This is a throwaway
# self-signed one that nothing trusts. It also has to be installed in the
# certificate store of the worker or server that runs the steps.
resource "octopusdeploy_certificate" "service_fabric_example" {
  name = "Service Fabric client certificate (OK to delete)"

  certificate_data = trimspace(<<-EOT
    -----BEGIN CERTIFICATE-----
    MIIBoTCCAUegAwIBAgIUK6L/RsqL9yg9sG4IcH9AwhB/Y8UwCgYIKoZIzj0EAwIw
    JjEkMCIGA1UEAwwbZXhhbXBsZSBvY3RvcHVzIGNlcnRpZmljYXRlMB4XDTI2MTIy
    MjA1MDI1OVoXDTI3MTIyMjA1MDI1OVowJjEkMCIGA1UEAwwbZXhhbXBsZSBvY3Rv
    cHVzIGNlcnRpZmljYXRlMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEkIRblXuo
    AJ8j//bnwfiVRuU5Qe6/YboufMYRf224JvRzSkHr00++2gx3XxFGlQMMXOCBHAmI
    onZiFPI/Ylrut6NTMFEwHQYDVR0OBBYEFHLJvmmIqkXuFWQALb1Mx/sujKipMB8G
    A1UdIwQYMBaAFHLJvmmIqkXuFWQALb1Mx/sujKipMA8GA1UdEwEB/wQFMAMBAf8w
    CgYIKoZIzj0EAwIDSAAwRQIhAOmxoR8Yvq4qPbKvTikHcIIHTzo2Lhb92BFKuczy
    3kEDAiAXnXghwb93Il71V7rMvPhik27pzkC2RQKbfQUBk67IyQ==
    -----END CERTIFICATE-----
    -----BEGIN PRIVATE KEY-----
    MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgJ0ZLomCpDCsex2UH
    3FrcAsY5PwDe2oFmuY6G/VrahsWhRANCAASQhFuVe6gAnyP/9ufB+JVG5TlB7r9h
    ui58xhF/bbgm9HNKQevTT77aDHdfEUaVAwxc4IEcCYiidmIU8j9iWu63
    -----END PRIVATE KEY-----
    EOT
  )
}

# security_mode decides which credentials are required:
#   Unsecure                 none
#   SecureClientCertificate  server_certificate_thumbprint and client_certificate_variable
#   SecureAzureAD            server_certificate_thumbprint, aad_credential_type = "UserCredential",
#                            aad_user_credential_username and aad_user_credential_password
#
# Always name it. Without it, a new target is Unsecure, even with credentials.
#
# Octopus checks the health of a target as soon as it is added, so health_status,
# status_summary and has_latest_calamari change shortly after this apply.
resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "example" {
  name                              = "Azure Service Fabric Cluster Deployment Target (OK to Delete)"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"

  connection_endpoint           = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
  security_mode                 = "SecureClientCertificate"
  server_certificate_thumbprint = "9f2b0c1d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b"

  # The ID of a certificate, not the name of a variable.
  client_certificate_variable = octopusdeploy_certificate.service_fabric_example.id
  certificate_store_location  = "LocalMachine"
  certificate_store_name      = "My"
}

# A cluster without security needs no credentials.
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "unsecure" {
#   name                = "Unsecured Azure Service Fabric Cluster Target (OK to Delete)"
#   environments        = [octopusdeploy_environment.service_fabric_example.id]
#   roles               = ["Development Team"]
#   connection_endpoint = "tcp://onpremcluster.example.local:19000"
#   security_mode       = "Unsecure"
# }

# Sign in with a user of Azure AD.
# variable "service_fabric_password" {
#   type      = string
#   sensitive = true
# }
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "azure_ad" {
#   name                          = "Azure Service Fabric Cluster Target Using Azure AD (OK to Delete)"
#   environments                  = [octopusdeploy_environment.service_fabric_example.id]
#   roles                         = ["Development Team"]
#   connection_endpoint           = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
#   security_mode                 = "SecureAzureAD"
#   server_certificate_thumbprint = "0a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3"
#   aad_credential_type           = "UserCredential"
#   aad_user_credential_username  = "deploy@example.onmicrosoft.com"
#   aad_user_credential_password  = var.service_fabric_password
# }
```
<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `connection_endpoint` (String) The endpoint of the cluster, for example `tcp://examplecluster.eastus.cloudapp.azure.com:19000`. Octopus does not check that it is an address.
- `environments` (List of String) The IDs of the environments the target belongs to. At least one is required. The order is not significant.
- `name` (String) The name of this resource.
- `roles` (List of String) The roles (target tags) of the target. At least one is required. The order is not significant. Octopus ignores case and keeps the spelling that another target of the space already uses.

### Optional

- `aad_client_credential_secret` (String, Sensitive) A client credential secret. Octopus does not use it, because it only signs in with `aad_credential_type = "UserCredential"`, and stores it as plain text that everyone who can see the target can read. Do not set it; the provider warns about it. When this is left out, a secret that Octopus holds is removed. The data sources leave it empty, because Terraform can't mask one value of their results.
- `aad_credential_type` (String) How the target signs in to Azure AD: `ClientCredential` or `UserCredential`. A new target gets `ClientCredential` when this is left out, but `security_mode = "SecureAzureAD"` only works with `UserCredential`.
- `aad_user_credential_password` (String, Sensitive) The password for `aad_user_credential_username`, required when `security_mode` is `SecureAzureAD`. White space around it is removed. Octopus never returns it, so an import cannot read it. After an import, an update keeps the stored password while the configuration does not name one, and refuses a new `connection_endpoint` until it does, because the cluster decides where Octopus signs in. A password that was removed in Octopus is planned again.
- `aad_user_credential_username` (String) The username used to sign in to a secure cluster, required when `security_mode` is `SecureAzureAD`.
- `certificate_store_location` (String) The certificate store location on the worker or server that runs the step, for example `CurrentUser`. A step uses `LocalMachine` when this is empty. Octopus does not check the value.
- `certificate_store_name` (String) The name of the certificate store on the worker or server that runs the step. A step uses `My` when this is empty. Octopus does not check the value.
- `client_certificate_variable` (String) The **ID of a certificate** in the Octopus certificate library, such as `octopusdeploy_certificate.example.id`, required when `security_mode` is `SecureClientCertificate`. Despite the name, the name of a variable does not work: health checks and deployments to the target then fail with `Could not find certificate with ID`. Octopus accepts any text, so the provider warns about a value that is not the ID of a certificate in the space. The certificate also has to be installed on the worker or server that runs the step.
- `default_worker_pool_id` (String) The ID of the worker pool that health checks and steps for this target run on. When this is left out, the pool that Octopus holds stays. Use `""` to remove it. Octopus does not check that the pool exists, so the provider warns when it does not find it.
- `endpoint` (Block List, Deprecated) (see [below for nested schema](#nestedblock--endpoint))
- `health_status` (String, Deprecated) Represents the health status of this deployment target. Valid health statuses are `HasWarnings`, `Healthy`, `Unavailable`, `Unhealthy`, or `Unknown`.
- `id` (String) The unique ID for this resource.
- `is_disabled` (Boolean) Whether the target is disabled, so that no deployment uses it. When this is left out, a new target is enabled and an existing one stays as it is in Octopus, so removing `is_disabled = true` does not enable the target. Set it to `false` for that.
- `machine_policy_id` (String) The ID of the machine policy of the target. When this is left out or empty, the policy that Octopus holds stays.
- `operating_system` (String, Deprecated)
- `security_mode` (String) How Octopus connects to the cluster: `Unsecure`, `SecureClientCertificate` or `SecureAzureAD`. A new target gets `Unsecure` when this is left out or empty, also when credentials are set. An existing target keeps its mode, so removing this does not switch off the security; set it to `Unsecure` for that.
- `server_certificate_thumbprint` (String) The thumbprint of the certificate of the cluster, required unless `security_mode` is `Unsecure`. Octopus stores any text, so the provider warns about a value that does not have 40 hexadecimal digits.
- `shell_name` (String, Deprecated)
- `shell_version` (String, Deprecated)
- `space_id` (String) The ID of the space of the target. A new value replaces the target. This is refused when Octopus holds `tenants`, `tenant_tags` or `is_disabled` that the configuration does not name, because the new target would not have them.
- `status` (String, Deprecated) The status of this resource. Valid statuses are `CalamariNeedsUpgrade`, `Disabled`, `NeedsUpgrade`, `Offline`, `Online`, or `Unknown`.
- `status_summary` (String, Deprecated) A summary elaborating on the status of this resource.
- `tenant_tags` (List of String) The canonical names of the tenant tags of the target, such as `Region/APAC`. When this is left out, the tags that Octopus holds stay. Use `[]` to remove them.
- `tenanted_deployment_participation` (String) Whether the target takes part in deployments with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes tenants and tags that the configuration does not name, and is refused together with ones that it names.
- `tenants` (List of String) The IDs of the tenants of the target. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. Without tenants and `tenant_tags`, a `Tenanted` target becomes `Untenanted`, and deployments without a tenant can use it, unless the mode is named. The order is not significant.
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
# A target in the space of the provider is imported by its ID, and one in another
# space by <space-id>:<machine-id>.
# Octopus never returns aad_user_credential_password, so an import cannot read
# it. Name it in the configuration, and the first plan afterwards sets it again.
terraform import [options] octopusdeploy_azure_service_fabric_cluster_deployment_target.<name> <machine-id>
terraform import [options] octopusdeploy_azure_service_fabric_cluster_deployment_target.<name> <space-id>:<machine-id>
```
