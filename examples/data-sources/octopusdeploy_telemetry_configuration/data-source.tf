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

# The one telemetry configuration the instance holds. It is system wide, so a
# space does not narrow it, and Octopus answers with it whether or not anything
# has ever written to it.
data "octopusdeploy_telemetry_configuration" "current" {}

# What the instance is told about itself, so the people who expect their usage of
# it to be leaving the building - or not to be - can be told which it is.
output "telemetry_reporting" {
  value = {
    enabled               = data.octopusdeploy_telemetry_configuration.current.enabled
    mode                  = data.octopusdeploy_telemetry_configuration.current.mode
    is_telemetry_enforced = data.octopusdeploy_telemetry_configuration.current.is_telemetry_enforced
  }
}

# Whether anything about how this instance is used reaches octopus.com at all: an
# instance reporting in the UsageOnly mode still reports, just not the content of
# what it holds.
output "anything_is_reported" {
  value = data.octopusdeploy_telemetry_configuration.current.enabled
}

# Whether the reporting of this instance can be changed at all: a licence
# enforcing telemetry obliges the instance to report everything, so a finding here
# explains why a configuration turning reporting off is refused rather than
# implying that someone turned it back on.
output "reporting_is_obliged" {
  value = data.octopusdeploy_telemetry_configuration.current.is_telemetry_enforced
}

# When the web portal stopped presenting the telemetry configuration of this
# instance as new, which Octopus moves back to the present whenever the
# configuration is written while that date is still ahead of it, so a recent date
# here says the configuration was written recently rather than that anyone looked
# at it.
output "stopped_being_presented_as_new" {
  value = data.octopusdeploy_telemetry_configuration.current.show_as_new_until
}
