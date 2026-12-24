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

# Every Octopus Deploy instance has a Default lifecycle.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_runbook" "restart_service" {
  description       = "Restarts the service that hosts the application."
  environment_scope = "Specified"
  environments      = [octopusdeploy_environment.example.id]
  name              = "Restart service"
  project_id        = octopusdeploy_project.example.id

  retention_policy_with_strategy {
    quantity_to_keep = 10
    strategy         = "Count"
    unit             = "Items"
  }
}

resource "octopusdeploy_runbook" "restart_cache" {
  description       = "Restarts the cache that the application depends on."
  environment_scope = "Specified"
  environments      = [octopusdeploy_environment.example.id]
  name              = "Restart cache"
  project_id        = octopusdeploy_project.example.id

  retention_policy_with_strategy {
    quantity_to_keep = 10
    strategy         = "Count"
    unit             = "Items"
  }
}

# The runbooks are named literally below, so `depends_on` makes Terraform read
# them after they exist. Without it the filters are read during planning and
# answer an empty list.

# every runbook in the space
data "octopusdeploy_runbooks" "all" {
  depends_on = [octopusdeploy_runbook.restart_service, octopusdeploy_runbook.restart_cache]
}

# every runbook belonging to one project
data "octopusdeploy_runbooks" "project" {
  project_id = octopusdeploy_project.example.id
  depends_on = [octopusdeploy_runbook.restart_service, octopusdeploy_runbook.restart_cache]
}

# runbooks whose name contains "Restart", within one project
data "octopusdeploy_runbooks" "restart" {
  project_id   = octopusdeploy_project.example.id
  partial_name = "Restart"
  depends_on   = [octopusdeploy_runbook.restart_service, octopusdeploy_runbook.restart_cache]
}

# specific runbooks by ID
data "octopusdeploy_runbooks" "by_id" {
  ids = [octopusdeploy_runbook.restart_service.id]
}

# Runbooks stored in Git in a version controlled project are read by setting both
# `project_id` and `git_ref`. That needs a project whose process is stored in a
# Git repository, so it is not part of this self-contained example:
#
# data "octopusdeploy_runbooks" "git" {
#   project_id = "Projects-456"
#   git_ref    = "main"
# }

output "runbook_names" {
  value = [for runbook in data.octopusdeploy_runbooks.project.runbooks : runbook.name]
}
