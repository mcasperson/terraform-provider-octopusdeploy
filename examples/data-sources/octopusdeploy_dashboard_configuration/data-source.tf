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

# A space of its own, so that this names a dashboard that has never been
# filtered. Such a space has no configuration of its own either, and Octopus
# reports it with the defaults it applies to it: no filters, no limit, and
# inactive projects shown. The task queue is stopped so that the space can be
# deleted again whatever its scheduled jobs have queued for it, and a space
# cannot be created at all without someone to manage it.
resource "octopusdeploy_space" "production" {
  name                        = "Example production space"
  is_task_queue_stopped       = true
  space_managers_team_members = ["Users-1"]
}

data "octopusdeploy_dashboard_configuration" "production" {
  space_id = octopusdeploy_space.production.id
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
