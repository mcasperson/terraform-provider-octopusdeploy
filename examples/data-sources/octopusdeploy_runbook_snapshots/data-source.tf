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

data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  take         = 1
}

resource "octopusdeploy_project_group" "payments" {
  name = "Payments"
}

resource "octopusdeploy_project" "billing" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Billing"
  project_group_id = octopusdeploy_project_group.payments.id
}

resource "octopusdeploy_runbook" "restart_cache" {
  name       = "Restart cache"
  project_id = octopusdeploy_project.billing.id
}

resource "octopusdeploy_runbook_snapshot" "before_upgrade" {
  name       = "Before the 2.0 upgrade"
  notes      = "Taken before Billing was upgraded to 2.0"
  project_id = octopusdeploy_project.billing.id
  runbook_id = octopusdeploy_runbook.restart_cache.id
}

resource "octopusdeploy_runbook_snapshot" "monthly_drill" {
  name       = "Cache restart drill"
  project_id = octopusdeploy_project.billing.id
  runbook_id = octopusdeploy_runbook.restart_cache.id
}

# The space wide collection endpoint of Octopus ignores every filter it is
# advertised as accepting, so `name` is matched exactly by the provider and
# `partial_name` is matched case-insensitively as a substring. The snapshots are
# named literally here, so `depends_on` makes Terraform read them after they exist.
data "octopusdeploy_runbook_snapshots" "before_upgrade" {
  name       = "Before the 2.0 upgrade"
  depends_on = [octopusdeploy_runbook_snapshot.before_upgrade]
}

output "before_upgrade_id" {
  value = data.octopusdeploy_runbook_snapshots.before_upgrade.runbook_snapshots[0].id
}

# Every snapshot whose name contains a word, regardless of case.
data "octopusdeploy_runbook_snapshots" "drills" {
  partial_name = "drill"
  depends_on   = [octopusdeploy_runbook_snapshot.monthly_drill]
}

# Specific snapshots by ID.
data "octopusdeploy_runbook_snapshots" "selected" {
  ids = [octopusdeploy_runbook_snapshot.before_upgrade.id]
}

# The snapshots of one project, read from the project scoped endpoint.
data "octopusdeploy_runbook_snapshots" "billing" {
  project_id = octopusdeploy_project.billing.id
  depends_on = [octopusdeploy_runbook_snapshot.before_upgrade, octopusdeploy_runbook_snapshot.monthly_drill]
}

# The snapshots of one runbook, read from the runbook scoped endpoint.
data "octopusdeploy_runbook_snapshots" "restart_cache" {
  runbook_id = octopusdeploy_runbook.restart_cache.id
  depends_on = [octopusdeploy_runbook_snapshot.before_upgrade, octopusdeploy_runbook_snapshot.monthly_drill]
}
