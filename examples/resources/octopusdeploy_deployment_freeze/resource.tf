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

# A freeze blocks deployments over one window of time. With no scope it covers
# every project in the space; octopusdeploy_deployment_freeze_project and
# octopusdeploy_deployment_freeze_tenant attach scopes to it. The window must end
# after it starts, and Octopus refuses one that has already finished with
# "The end date must be set in the future". Names are not unique, are capped at
# 200 characters, cannot be "all", and are stored exactly as written, so do not
# pad one. The two instants may each carry any UTC offset - this window runs from
# 14:00 UTC on the 22nd to 14:00 UTC on the 1st - Octopus keeps them as instants
# and reports them in UTC, while Terraform keeps the offset they were written with.
resource "octopusdeploy_deployment_freeze" "year_end" {
  name  = "Year end shutdown (OK to Delete)"
  start = "2030-12-23T00:00:00+10:00"
  end   = "2031-01-02T00:00:00+10:00"
}

# A recurring freeze repeats its window. Octopus reads the days of the week and
# dates of the month in the calendar named by utc_offset_in_minutes, so the same
# instants recur on different days as that offset changes. Octopus stores the
# offset but never returns it, so this configuration is the only record of it;
# left out, the offset written in start fixes the calendar instead. days_of_week
# must be written in the order Sunday, Monday, Tuesday, Wednesday, Thursday,
# Friday, Saturday, because that is the order Octopus answers them in.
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

# unit counts whole periods between occurrences and must be at least 1. A
# recurring freeze may hold a window that has already passed, because the
# schedule is what repeats it.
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
