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

# A freeze covers one window of time and blocks deployments in it. Octopus
# rejects a freeze whose end date has already passed, so both dates are written
# with their own UTC offset, which is how Octopus reports them back.
resource "octopusdeploy_deployment_freeze" "year_end" {
  name  = "Year end shutdown (OK to Delete)"
  start = "2030-12-23T00:00:00+10:00"
  end   = "2031-01-02T00:00:00+10:00"
}

# A second freeze, whose two instants are written with different UTC offsets.
# Octopus stores both as instants - this window runs from 02:00 to 06:00 UTC - so
# the offsets only say how the author reads them.
resource "octopusdeploy_deployment_freeze" "maintenance_window" {
  name  = "Maintenance window (OK to Delete)"
  start = "2030-06-01T02:00:00+00:00"
  end   = "2030-06-01T16:00:00+10:00"
}
