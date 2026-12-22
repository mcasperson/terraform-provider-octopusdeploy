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

# The one retention default configuration the instance holds. It is system wide,
# so a space does not narrow it, and Octopus answers with it whether or not
# anything has ever set a default on the instance: an instance that never has
# answers with no days at all, which is where it keeps everything forever.
data "octopusdeploy_retention_default_configuration" "current" {}

# What the instance keeps the things it retires for, for everything naming no
# retention policy of its own. This is null on an instance that has never had a
# default set, which is the state to question when a space that looks like it
# should be cleaning up after itself is not.
output "retention_default" {
  value = {
    retention_days = data.octopusdeploy_retention_default_configuration.current.retention_days
  }
}

# Whether this instance retires anything at all on the schedule it holds for the
# rest: a space, project or lifecycle naming no policy of its own is retired on
# this default, and an instance with no default keeps everything forever.
output "anything_is_retired_by_default" {
  value = data.octopusdeploy_retention_default_configuration.current.retention_days != null
}

# How long the oldest thing kept on that default can be, which is a useful number
# to compare against the age of the releases still on hand when a retention
# question is asked: anything younger than the default is kept whatever else is
# retired. The default is a number of days or nothing at all, so saying how long
# that is has to name both shapes of it.
locals {
  retention_days = data.octopusdeploy_retention_default_configuration.current.retention_days
}

output "kept_for" {
  value = local.retention_days != null ? "${local.retention_days} days" : "as long as the instance runs"
}
