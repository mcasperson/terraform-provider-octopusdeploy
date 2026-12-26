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
  take         = 1
}

resource "octopusdeploy_environment" "production" {
  name = "Freeze production (OK to Delete)"
}

resource "octopusdeploy_project_group" "retail" {
  name = "Freeze retail (OK to Delete)"
}

resource "octopusdeploy_project" "online_store" {
  name             = "Freeze online store (OK to Delete)"
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.retail.id
}

# A single freeze. Octopus refuses to create one that has already ended.
resource "octopusdeploy_deployment_freeze" "year_end" {
  name  = "Year end shutdown (OK to Delete)"
  start = "2030-12-23T00:00:00+10:00"
  end   = "2031-01-02T00:00:00+10:00"
}

# A freeze for every weekend, from Friday 18:00 to Monday 06:00. start is a Friday. Do not use type Weekly here, because
# Octopus ends a Weekly freeze at midnight between Saturday and Sunday. The schedule repeats in the UTC offset of start.
resource "octopusdeploy_deployment_freeze" "weekend" {
  name  = "Weekend (OK to Delete)"
  start = "2030-03-01T18:00:00+10:00"
  end   = "2030-03-04T06:00:00+10:00"

  recurring_schedule = {
    type     = "Daily"
    unit     = 7
    end_type = "Never"
  }
}

# A freeze on two evenings of each week. The days are those of utc_offset_in_minutes.
resource "octopusdeploy_deployment_freeze" "change_window" {
  name  = "Weekly change window (OK to Delete)"
  start = "2030-03-03T22:00:00+10:00"
  end   = "2030-03-03T23:30:00+10:00"

  recurring_schedule = {
    type                  = "Weekly"
    unit                  = 1
    utc_offset_in_minutes = 600
    end_type              = "OnDate"
    end_on_date           = "2031-03-31T23:59:59+10:00"
    days_of_week          = ["Sunday", "Wednesday"]
  }
}

# A freeze on the last Friday of each month, six times.
resource "octopusdeploy_deployment_freeze" "patch_window" {
  name  = "Last Friday patch window (OK to Delete)"
  start = "2030-01-25T09:00:00+10:00"
  end   = "2030-01-25T17:00:00+10:00"

  recurring_schedule = {
    type                  = "Monthly"
    unit                  = 1
    end_type              = "AfterOccurrences"
    end_after_occurrences = 6
    monthly_schedule_type = "DayOfMonth"
    day_number_of_month   = "L"
    day_of_week           = "Friday"
  }
}

# A freeze blocks nothing until it has a scope. This adds the same scope to each of them.
resource "octopusdeploy_deployment_freeze_project" "online_store" {
  for_each = {
    year_end      = octopusdeploy_deployment_freeze.year_end.id
    weekend       = octopusdeploy_deployment_freeze.weekend.id
    change_window = octopusdeploy_deployment_freeze.change_window.id
    patch_window  = octopusdeploy_deployment_freeze.patch_window.id
  }

  deploymentfreeze_id = each.value
  project_id          = octopusdeploy_project.online_store.id
  environment_ids     = [octopusdeploy_environment.production.id]
}
