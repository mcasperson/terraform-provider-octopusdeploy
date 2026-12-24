---
page_title: "octopusdeploy_project Resource - octopusdeploy"
subcategory: ""
description: |-
  This resource manages projects in Octopus Deploy.
---

# octopusdeploy_project (Resource)

This resource manages projects in Octopus Deploy.

~> Credentials are stored in state as plaintext. [Read more about sensitive data in state.](https://www.terraform.io/language/state/sensitive-data)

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

# A project must name an existing lifecycle and an existing project group. The
# default lifecycle of the space always exists, so it is read here.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

# Library variable sets are included by ID.
resource "octopusdeploy_library_variable_set" "example" {
  name = "Example library variable set"
}

# Project tags are canonical names in the form TagSetName/TagName, not tag IDs,
# and the tag set holding them must be scoped to projects.
resource "octopusdeploy_tag_set" "example" {
  name   = "Example tag set"
  scopes = ["Project"]
}

resource "octopusdeploy_tag" "example" {
  color      = "#0f6ba8"
  name       = "development"
  tag_set_id = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_project" "example" {
  default_guided_failure_mode          = "EnvironmentDefault"
  default_to_skip_if_already_installed = false
  description                          = "An example project."
  is_disabled                          = false
  is_discrete_channel_release          = false
  is_version_controlled                = false
  lifecycle_id                         = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name                                 = "Example project"
  project_group_id                     = octopusdeploy_project_group.example.id
  tenanted_deployment_participation    = "TenantedOrUntenanted"
  included_library_variable_sets       = [octopusdeploy_library_variable_set.example.id]
  project_tags                         = ["${octopusdeploy_tag_set.example.name}/${octopusdeploy_tag.example.name}"]

  # The logo of the project. "GET /api/icons/all" lists the icon IDs.
  icon = {
    id    = "rocket"
    color = "#5E2EA2"
  }

  connectivity_policy {
    allow_deployments_to_no_targets = false
    exclude_unhealthy_targets       = false
    skip_machine_behavior           = "SkipUnavailableMachines"
  }

  jira_service_management_extension_settings {
    connection_id             = "133d7fe602514060a48bc42ee9870f99"
    is_enabled                = false
    service_desk_project_name = "Example Service Desk Project"
  }

  servicenow_extension_settings {
    connection_id                       = "989034685e2c48c4b06a29286c9ef5cc"
    is_enabled                          = false
    is_state_automatically_transitioned = false
    standard_change_template_name       = "Example Standard Change Template"
  }

  # A template seeds a variable on the project's variable set.
  template {
    default_value = "example-default-value"
    help_text     = "example-help-text"
    label         = "example-label"
    name          = "example-template-value"
    display_settings = {
      "Octopus.ControlType" : "SingleLineText"
    }
  }
}
```

### Project from a Platform Hub project template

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

# The project template must already be published in Platform Hub and shared with
# this space. This one has the slug "web-service" and defines the parameters
# Site.Name (text), Api.Key (sensitive) and App.Package (package).
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  take         = 1
}

data "octopusdeploy_feeds" "built_in" {
  feed_type = "BuiltIn"
  take      = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example templated projects"
}

variable "api_key" {
  type      = string
  sensitive = true
  default   = "replace-me"
}

resource "octopusdeploy_project" "example" {
  name             = "Example templated project"
  project_group_id = octopusdeploy_project_group.example.id

  # Leave this out when the template manages the channels and lifecycles.
  lifecycle_id = data.octopusdeploy_lifecycles.default.lifecycles[0].id

  project_template = {
    slug         = "web-service"
    version_mask = "1.X"

    # Parameters that are not named here can be managed in Octopus.
    parameter_values = {
      "Site.Name" = "Checkout"
    }

    sensitive_parameter_values = {
      "Api.Key" = var.api_key
    }

    package_parameter_values = {
      "App.Package" = {
        package_id = "Acme.Checkout"
        feed_id    = data.octopusdeploy_feeds.built_in.feeds[0].id
      }
    }
  }
}
```

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `name` (String) The name of this resource.
- `project_group_id` (String) The project group ID associated with this project.

### Optional

- `allow_deployments_to_no_targets` (Boolean, Deprecated)
- `auto_create_release` (Boolean, Deprecated)
- `auto_deploy_release_overrides` (Block List) (see [below for nested schema](#nestedblock--auto_deploy_release_overrides))
- `cloned_from_project_id` (String) The ID of the project this project was cloned from.
- `connectivity_policy` (Block List) (see [below for nested schema](#nestedblock--connectivity_policy))
- `default_guided_failure_mode` (String)
- `default_to_skip_if_already_installed` (Boolean)
- `deployment_changes_template` (String) The template Octopus uses to render the deployment changes of a deployment. Set it to an empty string to clear it; leaving it out keeps the value Octopus holds. For a version controlled project it is stored in the repository, so a configured value is written to the default branch, and an omitted one is read from it.
- `deprovisioning_runbook_id` (String) The ID of the runbook to run when deprovisioning an ephemeral environment for this project.
- `description` (String) The description of this project.
- `discrete_channel_release` (Boolean, Deprecated) Treats releases of different channels to the same environment as a separate deployment dimension
- `git_anonymous_persistence_settings` (Block List) Provides Git-related persistence settings for a version-controlled project. (see [below for nested schema](#nestedblock--git_anonymous_persistence_settings))
- `git_github_app_persistence_settings` (Block List) Provides Git-related persistence settings for a version-controlled project, authenticating via a GitHub App connection. (see [below for nested schema](#nestedblock--git_github_app_persistence_settings))
- `git_library_persistence_settings` (Block List) Provides Git-related persistence settings for a version-controlled project. (see [below for nested schema](#nestedblock--git_library_persistence_settings))
- `git_username_password_persistence_settings` (Block List) Provides Git-related persistence settings for a version-controlled project. (see [below for nested schema](#nestedblock--git_username_password_persistence_settings))
- `icon` (Attributes) The icon Octopus shows as the logo of this project. Setting it replaces a logo that was uploaded as an image. Leaving it out keeps the logo Octopus holds, so removing it from the configuration does not reset the icon. (see [below for nested schema](#nestedatt--icon))
- `included_library_variable_sets` (Set of String) The list of included library variable set IDs.
- `is_disabled` (Boolean)
- `is_discrete_channel_release` (Boolean) Treats releases of different channels to the same environment as a separate deployment dimension
- `is_version_controlled` (Boolean)
- `jira_service_management_extension_settings` (Block List) Provides extension settings for the Jira Service Management (JSM) integration for this project. (see [below for nested schema](#nestedblock--jira_service_management_extension_settings))
- `lifecycle_id` (String) The lifecycle ID associated with this project. Required, unless `project_template` names a template that manages the lifecycles of its projects. Octopus ignores it for such a template.
- `project_tags` (Set of String) A list of project tags associated with this resource, as canonical names in the form `TagSetName/TagName`.
- `project_template` (Attributes) The Platform Hub project template this project is created from. The template has to be published and shared with the space of the project. Octopus cannot remove the link: when this is removed from the configuration, the project stays linked to the template and keeps its values, and Terraform no longer manages them. Adding it to a project that is not linked to the template replaces the project. (see [below for nested schema](#nestedatt--project_template))
- `provisioning_runbook_id` (String) The ID of the runbook to run when provisioning an ephemeral environment for this project.
- `release_creation_strategy` (Block List, Deprecated) (see [below for nested schema](#nestedblock--release_creation_strategy))
- `release_notes_template` (String) The template Octopus uses for the release notes of a new release. Set it to an empty string to clear it; leaving it out keeps the value Octopus holds. For a version controlled project it is stored in the repository, so a configured value is written to the default branch, and an omitted one is read from it.
- `servicenow_extension_settings` (Block List) Provides extension settings for the ServiceNow integration for this project. (see [below for nested schema](#nestedblock--servicenow_extension_settings))
- `slug` (String) A human-readable, unique identifier, used to identify a project.
- `space_id` (String) The space ID associated with this project.
- `template` (Block List) (see [below for nested schema](#nestedblock--template))
- `tenanted_deployment_participation` (String) The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`.
- `versioning_strategy` (Block List, Deprecated) (see [below for nested schema](#nestedblock--versioning_strategy))

### Read-Only

- `deployment_process_id` (String)
- `id` (String) The unique ID for this resource.
- `variable_set_id` (String)

<a id="nestedblock--auto_deploy_release_overrides"></a>
### Nested Schema for `auto_deploy_release_overrides`

Optional:

- `environment_id` (String)
- `release_id` (String)
- `tenant_id` (String)


<a id="nestedblock--connectivity_policy"></a>
### Nested Schema for `connectivity_policy`

Optional:

- `allow_deployments_to_no_targets` (Boolean)
- `exclude_unhealthy_targets` (Boolean)
- `skip_machine_behavior` (String)
- `target_roles` (List of String)


<a id="nestedblock--git_anonymous_persistence_settings"></a>
### Nested Schema for `git_anonymous_persistence_settings`

Required:

- `url` (String) The URL associated with these version control settings.

Optional:

- `base_path` (String) The base path associated with these version control settings.
- `default_branch` (String) The default branch associated with these version control settings.
- `protected_branches` (Set of String) A list of protected branch patterns.


<a id="nestedblock--git_github_app_persistence_settings"></a>
### Nested Schema for `git_github_app_persistence_settings`

Required:

- `github_connection_id` (String) The ID of the GitHub App connection to use for authenticating with the Git repository.
- `url` (String) The URL associated with these version control settings.

Optional:

- `base_path` (String) The base path associated with these version control settings.
- `default_branch` (String) The default branch associated with these version control settings.
- `protected_branches` (Set of String) A list of protected branch patterns.


<a id="nestedblock--git_library_persistence_settings"></a>
### Nested Schema for `git_library_persistence_settings`

Required:

- `git_credential_id` (String)
- `url` (String) The URL associated with these version control settings.

Optional:

- `base_path` (String) The base path associated with these version control settings.
- `default_branch` (String) The default branch associated with these version control settings.
- `protected_branches` (Set of String) A list of protected branch patterns.


<a id="nestedblock--git_username_password_persistence_settings"></a>
### Nested Schema for `git_username_password_persistence_settings`

Required:

- `password` (String, Sensitive) The password for the Git credential
- `url` (String) The URL associated with these version control settings.
- `username` (String) The username for the Git credential.

Optional:

- `base_path` (String) The base path associated with these version control settings.
- `default_branch` (String) The default branch associated with these version control settings.
- `protected_branches` (Set of String) A list of protected branch patterns.


<a id="nestedatt--icon"></a>
### Nested Schema for `icon`

Optional:

- `color` (String) The background color of the icon, as `#` followed by six hexadecimal digits, such as `#5E2EA2`. Required when `icon` is set.
- `id` (String) The ID of the icon, such as `rocket`. Required when `icon` is set. It is case-sensitive. `GET /api/icons/all` lists the icons of an Octopus instance.


<a id="nestedblock--jira_service_management_extension_settings"></a>
### Nested Schema for `jira_service_management_extension_settings`

Required:

- `connection_id` (String) The connection identifier associated with the extension settings.
- `is_enabled` (Boolean) Specifies whether or not this extension is enabled for this project.
- `service_desk_project_name` (String) The project name associated with this extension.


<a id="nestedatt--project_template"></a>
### Nested Schema for `project_template`

Required:

- `slug` (String) The slug of the project template. Changing it replaces the project.
- `version_mask` (String) The versions of the template this project uses: `1.X` for the latest version 1, `1.2.X` for the latest version 1.2, or `PreRelease` for the latest pre-release. Octopus moves the project to a new version in this range as soon as it is published.

Optional:

- `package_parameter_values` (Attributes Map) The packages of the template's package parameters, by parameter name. (see [below for nested schema](#nestedatt--project_template--package_parameter_values))
- `parameter_values` (Map of String) The values of the template's parameters, by parameter name. Names are case-sensitive. Give a parameter that selects an entity, such as an environment, a worker pool or a project, the ID of that entity, and separate several environments with a comma. Give a sensitive parameter a value here only to bind it to a variable, such as `#{MyVariable}`. Terraform ignores the parameters that no map names, so their values can be managed in Octopus. Removing a parameter from the map returns it to the default of the template.
- `sensitive_parameter_values` (Map of String, Sensitive) The values of the template's sensitive parameters, by parameter name. Octopus never returns them, so an import cannot read them. A version controlled project cannot hold them; bind the parameter to a variable in `parameter_values` instead.

<a id="nestedatt--project_template--package_parameter_values"></a>
### Nested Schema for `project_template.package_parameter_values`

Required:

- `feed_id` (String) The ID of the feed that holds the package.
- `package_id` (String) The ID of the package.

Optional:

- `version` (String) The version of the package. Leave it out to select the version when a release is created.



<a id="nestedblock--release_creation_strategy"></a>
### Nested Schema for `release_creation_strategy`

Optional:

- `channel_id` (String)
- `release_creation_package` (Block List) (see [below for nested schema](#nestedblock--release_creation_strategy--release_creation_package))
- `release_creation_package_step_id` (String)

<a id="nestedblock--release_creation_strategy--release_creation_package"></a>
### Nested Schema for `release_creation_strategy.release_creation_package`

Optional:

- `deployment_action` (String)
- `package_reference` (String)



<a id="nestedblock--servicenow_extension_settings"></a>
### Nested Schema for `servicenow_extension_settings`

Required:

- `connection_id` (String) The connection identifier associated with the extension settings.
- `is_enabled` (Boolean) Specifies whether or not this extension is enabled for this project.
- `is_state_automatically_transitioned` (Boolean) Specifies whether or not this extension will automatically transition the state of a deployment for this project.

Optional:

- `standard_change_template_name` (String) The name of the standard change template associated with this extension. If provided, deployments will create a standard change based on the provided template, otherwise a normal change will be created.


<a id="nestedblock--template"></a>
### Nested Schema for `template`

Required:

- `name` (String) The name of the variable set by the parameter. The name can contain letters, digits, dashes and periods.

Optional:

- `default_value` (String) A default value for the parameter, if applicable. This can be a hard-coded value or a variable reference.
- `display_settings` (Map of String) The display settings for the parameter.
- `help_text` (String) The help presented alongside the parameter input.
- `id` (String) The ID of the template parameter.
- `label` (String) The label shown beside the parameter when presented in the deployment process.


<a id="nestedblock--versioning_strategy"></a>
### Nested Schema for `versioning_strategy`

Optional:

- `donor_package` (Block List) (see [below for nested schema](#nestedblock--versioning_strategy--donor_package))
- `donor_package_step_id` (String)
- `template` (String)

<a id="nestedblock--versioning_strategy--donor_package"></a>
### Nested Schema for `versioning_strategy.donor_package`

Optional:

- `deployment_action` (String)
- `package_reference` (String)

## Import

Import is supported using the following syntax:

```shell
terraform import [options] octopusdeploy_project.<name> <project-id>
```
