---
page_title: "octopusdeploy_variable Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages variables in Octopus Deploy.
---

# octopusdeploy_variable (Resource)

This resource manages variables in Octopus Deploy.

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

# A variable belongs to an owner, and the owner here is a project. The project
# needs an existing lifecycle and project group, so the snippet creates both.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example variable project group (OK to Delete)"
}

resource "octopusdeploy_project" "example" {
  name             = "Example variable project (OK to Delete)"
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.example.id
}

# Account, certificate and worker pool variables hold the ID of the thing they
# point at, so each of those is created or looked up here.
data "octopusdeploy_worker_pools" "default" {
  name = "Default Worker Pool"
}

resource "octopusdeploy_username_password_account" "example" {
  name     = "Example username password account (OK to Delete)"
  username = "deploy"
  password = "###########" # get from secure environment/store
}

resource "octopusdeploy_aws_account" "example" {
  name       = "Example AWS account (OK to Delete)"
  access_key = "AKIAIOSFODNN7EXAMPLE"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" # required; get from secure environment/store
  region     = "us-east-2"
}

resource "octopusdeploy_azure_service_principal" "example" {
  name            = "Example Azure service principal account (OK to Delete)"
  application_id  = "11111111-1111-1111-1111-111111111111"
  subscription_id = "22222222-2222-2222-2222-222222222222"
  tenant_id       = "33333333-3333-3333-3333-333333333333"
  password        = "###########" # required; get from secure environment/store
}

resource "octopusdeploy_gcp_account" "example" {
  name     = "Example GCP account (OK to Delete)"
  json_key = "json-key"
}

resource "octopusdeploy_generic_oidc_account" "example" {
  name                   = "Example generic OpenID Connect account (OK to Delete)"
  execution_subject_keys = ["space", "project"]
  audience               = "api://default"
}

# A throwaway self-signed certificate, made with
#
#   openssl req -x509 -newkey ec:<(openssl ecparam -name prime256v1) -nodes \
#     -keyout key.pem -out cert.pem -days 365 -subj "/CN=example octopus certificate"
#
# which is why it is safe to publish here: nothing trusts it.
resource "octopusdeploy_certificate" "example" {
  name  = "Example service certificate (OK to Delete)"
  notes = "Self-signed example certificate, trusted by nothing"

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

# The variables themselves, all owned by the project above.

# create a String variable
resource "octopusdeploy_variable" "string_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "String"
  name     = "My String Value (OK to Delete)"
  value    = "PlainText"
}

# create a Sensitive variable; is_sensitive must be true when type is Sensitive
resource "octopusdeploy_variable" "sensitive_variable" {
  owner_id        = octopusdeploy_project.example.id
  type            = "Sensitive"
  name            = "My Sensitive Value (OK to Delete)"
  is_sensitive    = true
  sensitive_value = "YourSecrets"
}

# create a prompted variable
resource "octopusdeploy_variable" "prompted_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "String"
  name     = "My Prompted Variable (OK to Delete)"
  prompt {
    description = "Variable Description"
    is_required = true
    label       = "Variable Label"
  }
}

# create a WorkerPool variable
resource "octopusdeploy_variable" "workerpool_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "WorkerPool"
  name     = "My WorkerPool (OK to Delete)"
  value    = data.octopusdeploy_worker_pools.default.worker_pools[0].id
}

# create an Amazon web services account variable
resource "octopusdeploy_variable" "amazon_web_services_account_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "AmazonWebServicesAccount"
  name     = "My AWS Account (OK to Delete)"
  value    = octopusdeploy_aws_account.example.id
}

# create an Azure service principal account variable
resource "octopusdeploy_variable" "azure_service_principal_account_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "AzureAccount"
  name     = "My Azure Service Principal Account (OK to Delete)"
  value    = octopusdeploy_azure_service_principal.example.id
}

# create a Google Cloud account variable
resource "octopusdeploy_variable" "google_cloud_account_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "GoogleCloudAccount"
  name     = "My Google Cloud Account (OK to Delete)"
  value    = octopusdeploy_gcp_account.example.id
}

# create a UsernamePassword account variable
resource "octopusdeploy_variable" "usernamepassword_account_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "UsernamePasswordAccount"
  name     = "My UsernamePassword Account (OK to Delete)"
  value    = octopusdeploy_username_password_account.example.id
}

# create a generic OpenID Connect account variable
resource "octopusdeploy_variable" "generic_oidc_account_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "GenericOidcAccount"
  name     = "My Generic OIDC Account (OK to Delete)"
  value    = octopusdeploy_generic_oidc_account.example.id
}

# create a Certificate variable
resource "octopusdeploy_variable" "certificate_variable" {
  owner_id = octopusdeploy_project.example.id
  type     = "Certificate"
  name     = "My Certificate (OK to Delete)"
  value    = octopusdeploy_certificate.example.id
}
```

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `name` (String) The name of this resource.
- `type` (String) The type of variable represented by this resource. Valid types are `AmazonWebServicesAccount`, `AzureAccount`, `GoogleCloudAccount`, `UsernamePasswordAccount`, `Certificate`, `Sensitive`, `String`, `WorkerPool`, `GenericOidcAccount`.

### Optional

- `description` (String) The description of this variable.
- `is_editable` (Boolean, Deprecated) Has no effect. Octopus ignores this value, and the provider does not read it back, because Octopus reports whether the calling user can edit the variable rather than a property of the variable.
- `is_sensitive` (Boolean) Indicates whether or not this resource is considered sensitive and should be kept secret.
- `owner_id` (String) The ID of the project or library variable set that owns this variable, such as `Projects-123`.
- `project_id` (String, Deprecated)
- `prompt` (Block List) (see [below for nested schema](#nestedblock--prompt))
- `scope` (Block List) (see [below for nested schema](#nestedblock--scope))
- `sensitive_value` (String, Sensitive)
- `space_id` (String) The space ID associated with this variable.
- `value` (String) The value of the variable. For a `String` variable this is the text itself. For the account, certificate and `WorkerPool` types it is the ID of the account, certificate or worker pool, such as `Accounts-123`.

### Read-Only

- `id` (String) The unique ID for this resource.

<a id="nestedblock--prompt"></a>
### Nested Schema for `prompt`

Optional:

- `description` (String) The description of this variable prompt option.
- `display_settings` (Block List) (see [below for nested schema](#nestedblock--prompt--display_settings))
- `is_required` (Boolean)
- `label` (String)

<a id="nestedblock--prompt--display_settings"></a>
### Nested Schema for `prompt.display_settings`

Required:

- `control_type` (String) The type of control for rendering this prompted variable. Valid types are `SingleLineText`, `MultiLineText`, `Checkbox`, `Select`.

Optional:

- `select_option` (Block List) If the `control_type` is `Select`, then this value defines an option. (see [below for nested schema](#nestedblock--prompt--display_settings--select_option))

<a id="nestedblock--prompt--display_settings--select_option"></a>
### Nested Schema for `prompt.display_settings.select_option`

Required:

- `display_name` (String) The display name for the select value
- `value` (String) The select value




<a id="nestedblock--scope"></a>
### Nested Schema for `scope`

Optional:

- `actions` (List of String) A list of actions that are scoped to this variable value.
- `channels` (List of String) A list of channels that are scoped to this variable value.
- `environments` (List of String) A list of environments that are scoped to this variable value.
- `machines` (List of String) A list of machines that are scoped to this variable value.
- `processes` (List of String) A list of processes that are scoped to this variable value.
- `roles` (List of String) A list of roles that are scoped to this variable value.
- `tenant_tags` (List of String) A list of tenant tags that are scoped to this variable value.

## Import

Import is supported using the following syntax:

```shell
terraform import [options] octopusdeploy_variable.<name> <owner-id>:<variable-id>

# A variable outside the space of the provider
terraform import [options] octopusdeploy_variable.<name> <space-id>:<owner-id>:<variable-id>
```
