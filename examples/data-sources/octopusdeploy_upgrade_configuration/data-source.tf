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

# The one upgrade configuration the instance holds. It is system wide, so a space
# does not narrow it, and Octopus answers with it whether or not the instance has
# ever asked for a newer version of itself.
data "octopusdeploy_upgrade_configuration" "current" {}

# What the instance is told about the newer versions of itself it looks for, so
# the audiences that expect to be told - and the ones that expect not to be - can
# be told what to expect.
output "upgrade_policy" {
  value = {
    allow_checking     = data.octopusdeploy_upgrade_configuration.current.allow_checking
    include_statistics = data.octopusdeploy_upgrade_configuration.current.include_statistics
    notification_mode  = data.octopusdeploy_upgrade_configuration.current.notification_mode
  }
}

# Whether anyone looking at this instance will ever be told an upgrade is
# available: an instance asking but never showing is the configuration to question
# when a newer version is known to the instance and nobody on screen has noticed.
output "anyone_is_told" {
  value = data.octopusdeploy_upgrade_configuration.current.allow_checking &&
    data.octopusdeploy_upgrade_configuration.current.notification_mode != "NeverShow"
}

# Whether this instance still reports usage statistics through the upgrade
# configuration, which Octopus marks deprecated in favour of the telemetry
# configuration of the instance, so a true here is worth reconciling with what
# that reports.
output "statistics_sent_the_old_way" {
  value = data.octopusdeploy_upgrade_configuration.current.include_statistics
}
