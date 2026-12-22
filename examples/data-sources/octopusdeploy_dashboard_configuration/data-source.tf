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

# The configuration of the space the provider is configured with, which Octopus
# resolves to the default space when the provider names none. Octopus keeps the
# configuration for the user who set it, so this is the project dashboard of the
# user the provider authenticates as.
data "octopusdeploy_dashboard_configuration" "current" {
}

output "current_project_limit" {
  value = data.octopusdeploy_dashboard_configuration.current.project_limit
}

# A space of its own. A space that has never been filtered has no configuration
# of its own either, and is reported with the defaults Octopus applies to it: no
# filters, no limit, and inactive projects shown.
data "octopusdeploy_dashboard_configuration" "production" {
  space_id = "Spaces-2"
}

output "production_dashboard_filters" {
  value = {
    project_groups = data.octopusdeploy_dashboard_configuration.production.included_project_group_ids
    projects       = data.octopusdeploy_dashboard_configuration.production.included_project_ids
    environments   = data.octopusdeploy_dashboard_configuration.production.included_environment_ids
    tenants        = data.octopusdeploy_dashboard_configuration.production.included_tenant_ids
    project_tags   = data.octopusdeploy_dashboard_configuration.production.included_project_tags
    tenant_tags    = data.octopusdeploy_dashboard_configuration.production.included_tenant_tags
  }
}
