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

# The one maintenance configuration the instance holds. It is system wide, so a
# space does not narrow it, and Octopus answers with it whether or not anything has
# ever written to it: an instance no one has put into maintenance mode answers with
# the mode it was installed holding, which is not being in maintenance mode.
data "octopusdeploy_maintenance_configuration" "current" {}

# Whether this instance is currently under maintenance, and the mode it reports for
# itself. This is the mode the instance holds rather than the mode a configuration
# asked for, so a mode entered or left from the web interface of the instance shows
# up here.
output "maintenance" {
  value = {
    id                     = data.octopusdeploy_maintenance_configuration.current.id
    is_in_maintenance_mode = data.octopusdeploy_maintenance_configuration.current.is_in_maintenance_mode
  }
}

# Whether changes are currently being refused for everyone who cannot administer
# the instance. This says what the instance thinks it is doing rather than whether
# any particular change was refused for any particular person: an administrator,
# and an API key of one, keeps being able to make changes while the instance is in
# maintenance mode.
output "changes_are_being_refused" {
  value = data.octopusdeploy_maintenance_configuration.current.is_in_maintenance_mode
}

# What to tell the people whose changes were refused while the instance is under
# maintenance. The mode gates what non-administrators may change and says so on the
# status of the instance; it does not pause anything, so the tasks the instance was
# already running are still running while this says they should wait.
output "what_to_expect" {
  value = data.octopusdeploy_maintenance_configuration.current.is_in_maintenance_mode ?
  "the instance is under maintenance: wait, or ask an administrator" :
  "the instance is open to changes from everyone its permissions allow"
}
