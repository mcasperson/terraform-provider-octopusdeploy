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

# Octopus keeps one retention default configuration for the whole instance, so it
# belongs to no space, every space shares it, and it holds the retention policy
# Octopus falls back on for everything that names none of its own: a lifecycle, a
# project or a space leaving retention unset is retired on this schedule.
# Destroying this resource changes nothing: Octopus offers no way of removing the
# configuration, so the default written here is what the instance keeps until
# something else writes it.
resource "octopusdeploy_retention_default_configuration" "instance" {
  # How many days Octopus keeps the things it retires. Octopus reports no default
  # for an instance holding none, which is where it keeps everything forever, so
  # naming days here is what switches retention on for everything that has no
  # policy of its own. A count above the limit the licence of the instance allows
  # is refused by Octopus, and a negative count is refused before anything is
  # asked of it.
  retention_days = 90
}

# What the instance currently holds. Octopus answers the whole configuration with
# every read, so nothing here is known only to the state, and an instance holding
# no default answers with no days at all rather than with zero.
output "retention_default" {
  value = {
    retention_days = octopusdeploy_retention_default_configuration.instance.retention_days
  }
}

# Clearing the default is done by naming nothing: Octopus replaces the whole
# configuration with every request it accepts and this configuration holds one
# setting, so a configuration without one leaves the instance holding no default
# and keeping everything forever. This is not the same as retention_days = 0,
# which is a default of no days at all.
#
#   resource "octopusdeploy_retention_default_configuration" "cleared" {}
#
# Because the same absence both clears the default and asks for nothing, a default
# set in the web interface is adopted by naming it here rather than by leaving the
# attribute out:
#
#   resource "octopusdeploy_retention_default_configuration" "adopted" {
#     retention_days = 30
#   }
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for this default to land in.
#
# Everything that names a retention policy of its own - a lifecycle phase, a
# project, or the default retention policy of a space - is retired on that policy
# rather than on this one, so this default governs only the remainder.
