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

# Octopus keeps one telemetry configuration for the whole instance, so it belongs
# to no space, every space shares it, and it governs whether the instance reports
# how it is used to octopus.com and how much of that reporting it makes.
# Destroying this resource changes nothing: Octopus offers no way of removing the
# configuration, so the reporting written here is what the instance keeps until
# something else writes it.
resource "octopusdeploy_telemetry_configuration" "instance" {
  # Whether the instance reports how it is used at all. An instance not reporting
  # leaves nothing for mode to narrow, and a licence that enforces telemetry
  # refuses this being turned off at all.
  enabled = false

  # How much the instance reports while it reports: All reports everything
  # Octopus collects, including the names and shapes of what the instance holds,
  # while UsageOnly reports how the instance is used and withholds the content of
  # what it holds.
  mode = "UsageOnly"
}

# What the instance currently holds, which is everything this configuration
# reports back: Octopus answers the whole configuration with every read, so
# nothing here is known only to the state.
output "telemetry_reporting" {
  value = {
    enabled               = octopusdeploy_telemetry_configuration.instance.enabled
    mode                  = octopusdeploy_telemetry_configuration.instance.mode
    is_telemetry_enforced = octopusdeploy_telemetry_configuration.instance.is_telemetry_enforced
    show_as_new_until     = octopusdeploy_telemetry_configuration.instance.show_as_new_until
  }
}

# Whether an instance switched off here can be switched back on again by anyone
# with access to it: a licence enforcing telemetry means an instance cannot be
# left reporting nothing, and the instance refuses such a request rather than
# accepting it.
output "reporting_can_be_turned_off" {
  value = !octopusdeploy_telemetry_configuration.instance.is_telemetry_enforced
}

# A configuration naming one of the two settings is still a whole pair of them:
# Octopus reads a request naming no reporting flag as asking for reporting to
# stop, and reads one naming no mode as asking to keep the mode it holds, so the
# provider always writes both, taking whatever a configuration leaves out from
# what the instance already holds. This is how a change to the content of the
# reporting alone lands without turning reporting on or off:
#
#   resource "octopusdeploy_telemetry_configuration" "content" {
#     mode = "All"
#   }
#
# An instance whose reporting was switched in the web interface is adopted the
# same way, by naming nothing at all:
#
#   resource "octopusdeploy_telemetry_configuration" "adopted" {}
#
# The settings of that configuration then hold whatever the instance was holding,
# which on an instance that has never been configured is the reporting Octopus
# installs it with: enabled, and in the All mode.
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for these settings to land in.
