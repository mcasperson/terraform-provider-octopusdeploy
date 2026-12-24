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
