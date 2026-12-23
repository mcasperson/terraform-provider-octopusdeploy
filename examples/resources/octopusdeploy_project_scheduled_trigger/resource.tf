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

data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example scheduled trigger group"
}

resource "octopusdeploy_environment" "example" {
  name = "Example scheduled trigger environment"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example scheduled trigger project"
  project_group_id = octopusdeploy_project_group.example.id
}

# Deploys a new release to the environment at 06:00 on weekdays, as set by the
# cron expression.
resource "octopusdeploy_project_scheduled_trigger" "cron_example" {
  name        = "Cron example"
  description = "Creates and deploys a new release on weekday mornings"
  project_id  = octopusdeploy_project.example.id
  space_id    = octopusdeploy_project.example.space_id

  deploy_new_release_action {
    destination_environment_id = octopusdeploy_environment.example.id
  }

  cron_expression_schedule {
    cron_expression = "0 0 06 * * Mon-Fri"
  }
}

# Runs once a day on the listed days. Octopus returns days_of_week from Sunday to
# Saturday, so list the days in that order; any other order is planned as a
# change on every plan.
resource "octopusdeploy_project_scheduled_trigger" "once_daily_example" {
  name        = "Once daily example"
  description = "Creates and deploys a new release once a day"
  project_id  = octopusdeploy_project.example.id
  space_id    = octopusdeploy_project.example.space_id
  timezone    = "UTC"

  deploy_new_release_action {
    destination_environment_id = octopusdeploy_environment.example.id
  }

  once_daily_schedule {
    start_time   = "2026-01-01T09:00:00"
    days_of_week = ["Monday", "Tuesday", "Wednesday"]
  }
}
