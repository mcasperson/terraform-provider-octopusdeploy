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

# The space whose default runbook run retention policy is read. Every space has
# one, whether or not anyone has ever set it, so the read always answers. This
# looks up the space the provider is configured for; name any space you want
# instead.
data "octopusdeploy_space" "example" {
  name = "Default"
}

data "octopusdeploy_space_default_runbook_retention_policy" "example" {
  space_id = data.octopusdeploy_space.example.id
}

output "runbook_retention" {
  value = {
    id               = data.octopusdeploy_space_default_runbook_retention_policy.example.id
    space_id         = data.octopusdeploy_space_default_runbook_retention_policy.example.space_id
    strategy         = data.octopusdeploy_space_default_runbook_retention_policy.example.strategy
    quantity_to_keep = data.octopusdeploy_space_default_runbook_retention_policy.example.quantity_to_keep
    unit             = data.octopusdeploy_space_default_runbook_retention_policy.example.unit
  }
}

# This is the policy applied to runbook runs in a runbook that names no retention
# policy of its own. A space that has never had a policy set answers Count, 100
# Items, as this space does. "Forever" is only answered once a policy has been
# set to it, and keeps runs whatever else happens. This output is true when a
# count of runs is kept and older runs are retired.
output "runbook_runs_are_retired_by_default" {
  value = data.octopusdeploy_space_default_runbook_retention_policy.example.strategy == "Count"
}
