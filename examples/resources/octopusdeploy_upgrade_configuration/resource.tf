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

# Octopus keeps one upgrade configuration for the whole instance, so it belongs
# to no space, every space shares it, and it governs whether the instance asks
# octopus.com whether a newer version of itself is available and which of the
# notifications that check produces its web portal shows. Destroying this
# resource changes nothing: Octopus offers no way of removing the configuration,
# so the policy written here is what the instance keeps until something else
# writes it.
resource "octopusdeploy_upgrade_configuration" "instance" {
  # Whether the instance asks octopus.com whether a newer version of itself is
  # available. Every upgrade notification there is to show comes from this check,
  # so an instance that does not ask has nothing for notification_mode to select
  # between, and the version it believes is newest stops moving.
  allow_checking = true

  # Whether the instance sends usage statistics along with the upgrade check.
  # Octopus marks this deprecated in favour of the telemetry configuration of the
  # instance, and still requires a value for it with every request it accepts, so
  # the provider always writes one.
  include_statistics = false

  # Which of the notifications the check produces the web portal shows:
  # AlwaysShow shows every one, ShowOnlyMajorMinor shows the ones announcing a
  # major or a minor version and hides the ones announcing a patch, and NeverShow
  # hides them all without stopping the check that produced them, which leaves
  # the version the instance believes is newest on record while nobody is told.
  notification_mode = "ShowOnlyMajorMinor"
}

# What the instance currently holds, which is everything this configuration
# reports back: Octopus answers the whole configuration with every read, so
# nothing here is known only to the state.
output "upgrade_policy" {
  value = {
    allow_checking     = octopusdeploy_upgrade_configuration.instance.allow_checking
    include_statistics = octopusdeploy_upgrade_configuration.instance.include_statistics
    notification_mode  = octopusdeploy_upgrade_configuration.instance.notification_mode
  }
}

# A configuration naming one setting of the three is still a whole
# configuration: Octopus requires all three with every request it accepts, so the
# provider writes the settings the state already holds for whatever a
# configuration leaves out. This is how a change to the notifications alone lands
# without turning the upgrade check on or off:
#
#   resource "octopusdeploy_upgrade_configuration" "notifications" {
#     notification_mode = "NeverShow"
#   }
#
# An instance whose policy was set in the web interface is adopted the same way,
# by naming nothing at all:
#
#   resource "octopusdeploy_upgrade_configuration" "adopted" {}
#
# The settings of that configuration then hold whatever the instance was holding,
# which on an instance that has never been configured is the always-show policy
# Octopus installs it with.
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for these settings to land in.
