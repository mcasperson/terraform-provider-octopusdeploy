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

# The space wide collection endpoint of Octopus ignores every filter it is
# advertised as accepting, so `name` is matched exactly by the provider and
# `partial_name` is matched case-insensitively as a substring.
data "octopusdeploy_runbook_snapshots" "before_upgrade" {
  name = "Before the 2.0 upgrade"
}

output "before_upgrade_id" {
  value = data.octopusdeploy_runbook_snapshots.before_upgrade.runbook_snapshots[0].id
}

# Every snapshot whose name contains a word, regardless of case.
data "octopusdeploy_runbook_snapshots" "drills" {
  partial_name = "drill"
}

# Specific snapshots by ID.
data "octopusdeploy_runbook_snapshots" "selected" {
  ids = [data.octopusdeploy_runbook_snapshots.before_upgrade.runbook_snapshots[0].id]
}

# The snapshots of one project, read from the project scoped endpoint.
data "octopusdeploy_runbook_snapshots" "billing" {
  project_id = octopusdeploy_project.billing.id
}

# The snapshots of one runbook, read from the runbook scoped endpoint.
data "octopusdeploy_runbook_snapshots" "restart_cache" {
  runbook_id = octopusdeploy_runbook.restart_cache.id
}

# The snapshot a runbook publishes, which the runbook names.
data "octopusdeploy_runbook_snapshots" "published" {
  ids = [octopusdeploy_runbook.scheduled_restart.published_runbook_snapshot_id]
}

# Snapshots in another space.
data "octopusdeploy_runbook_snapshots" "other_space" {
  space_id     = "Spaces-2"
  partial_name = "upgrade"
}
