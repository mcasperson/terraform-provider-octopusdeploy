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

# Octopus keeps one maintenance configuration for the whole instance, so it
# belongs to no space, every space shares it, and it holds the single setting of
# whether the instance treats itself as being under maintenance. Destroying this
# resource changes nothing: Octopus offers no way of removing the configuration,
# so the instance stays in whatever mode was last written to it, which is why a
# configuration of this type is destroyed leaving an instance that was put into
# maintenance mode by it still in maintenance mode.
resource "octopusdeploy_maintenance_configuration" "instance" {
  # Whether the instance treats itself as being under maintenance. While it does,
  # Octopus refuses changes asked for by anyone who cannot administer the
  # instance - telling them the server is undergoing maintenance - and leaves
  # reads, and the routes needed to get the instance out of maintenance again,
  # open to everyone.
  #
  # The mode is a notice to the people using the instance and a gate on what they
  # are allowed to change rather than a pause: the tasks the instance has already
  # been asked to run keep running, its triggers keep firing, and nothing else
  # about it stops. An administrator, and an API key of one, can keep making
  # changes while it is on, which is how the instance is taken out of maintenance
  # again.
  #
  # Octopus requires the mode with every request it accepts, so leaving this
  # attribute out does not turn maintenance off: it keeps whatever mode the
  # instance already holds, which is how a mode entered from the web interface of
  # the instance is adopted without being named here. An instance is installed not
  # being in maintenance mode.
  is_in_maintenance_mode = true
}

# What the instance currently reports for itself. Octopus answers the whole
# configuration with every read, so nothing here is known only to the state.
output "maintenance" {
  value = {
    id                     = octopusdeploy_maintenance_configuration.instance.id
    is_in_maintenance_mode = octopusdeploy_maintenance_configuration.instance.is_in_maintenance_mode
  }
}

# Whether the instance is currently refusing changes from everyone who cannot
# administer it, which is what the people whose changes were refused are told to
# wait for.
output "instance_is_under_maintenance" {
  value = octopusdeploy_maintenance_configuration.instance.is_in_maintenance_mode
}

# Taking the instance out of maintenance mode is written the same way as putting it
# into one:
#
#   resource "octopusdeploy_maintenance_configuration" "instance" {
#     is_in_maintenance_mode = false
#   }
#
# An instance that was put into maintenance mode from its own web interface, or by
# another tool, is adopted by naming nothing at all:
#
#   resource "octopusdeploy_maintenance_configuration" "adopted" {}
#
# That configuration then holds the mode the instance was already in, which is what
# stops Terraform from taking an instance out of maintenance mode just because a
# configuration was written for it.
#
# Two resources of this type in one configuration manage the same document, so each
# one rewrites the mode the other wrote; one of them per instance is all Octopus
# has for this mode to land in.
#
# Destroying this resource leaves the mode where it is. Where an instance has to be
# brought out of maintenance mode as part of a change being applied, name the mode
# as false rather than removing the resource.
#
# On a cluster, the nodes other than the one that answered this write learn the
# mode from an event the change publishes rather than reading it for every request,
# so a node can report a mode the instance has already been moved out of, or the
# other way around, briefly after a change; the maintenance configuration itself
# always answers with the mode the instance holds.
