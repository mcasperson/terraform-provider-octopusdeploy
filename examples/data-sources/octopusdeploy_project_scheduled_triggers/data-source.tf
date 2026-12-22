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

# A scheduled trigger belongs to a project, so the data source has to name one.
# This example creates the project and two triggers on different schedules, then
# reads them back.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Scheduled trigger example group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Scheduled trigger example project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Scheduled trigger example environment"
}

# One action block and one schedule block make up a scheduled trigger. Each
# reports the schedule it was written with, so the data source can tell them
# apart.
resource "octopusdeploy_project_scheduled_trigger" "daily" {
  name       = "Scheduled trigger example daily"
  project_id = octopusdeploy_project.example.id
  space_id   = octopusdeploy_project.example.space_id
  timezone   = "UTC"

  deploy_new_release_action {
    destination_environment_id = octopusdeploy_environment.example.id
  }

  once_daily_schedule {
    start_time   = "2026-01-01T09:30:00"
    days_of_week = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday"]
  }
}

resource "octopusdeploy_project_scheduled_trigger" "cron" {
  name       = "Scheduled trigger example cron"
  project_id = octopusdeploy_project.example.id
  space_id   = octopusdeploy_project.example.space_id
  timezone   = "UTC"

  deploy_latest_release_action {
    source_environment_id      = octopusdeploy_environment.example.id
    destination_environment_id = octopusdeploy_environment.example.id
    should_redeploy            = true
  }

  cron_expression_schedule {
    cron_expression = "0 3 * * 0"
  }
}

# With no filter beyond the project this returns every scheduled trigger the
# project holds, in name order: the schedule and action the trigger was written
# with, and null for the ones it was not.
data "octopusdeploy_project_scheduled_triggers" "example" {
  project_id = octopusdeploy_project.example.id

  # The data source depends on the project alone, so without this it can be
  # read before the triggers exist and answer with nothing.
  depends_on = [
    octopusdeploy_project_scheduled_trigger.daily,
    octopusdeploy_project_scheduled_trigger.cron,
  ]
}

# A trigger runs on exactly one of the four schedules, so reading one back means
# picking whichever of them is present.
output "scheduled_triggers" {
  value = [
    for trigger in data.octopusdeploy_project_scheduled_triggers.example.project_scheduled_triggers : {
      id                    = trigger.id
      name                  = trigger.name
      timezone              = trigger.timezone
      once_daily_schedule   = trigger.once_daily_schedule
      cron_expression       = trigger.cron_expression_schedule != null ? trigger.cron_expression_schedule.cron_expression : null
      deploy_new_release    = trigger.deploy_new_release_action != null
      deploy_latest_release = trigger.deploy_latest_release_action != null
      is_disabled           = trigger.is_disabled
    }
  ]
}
