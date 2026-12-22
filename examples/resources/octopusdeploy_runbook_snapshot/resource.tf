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

# A snapshot freezes the runbook process and the project variables, and names the
# package versions a run uses. Octopus takes those copies when the snapshot is
# created, so the frozen IDs and the assembled date are reported by the resource
# rather than declared.
resource "octopusdeploy_runbook_snapshot" "before_upgrade" {
  name       = "Before the 2.0 upgrade"
  notes      = "Taken before Billing was upgraded to 2.0"
  project_id = octopusdeploy_project.billing.id
  runbook_id = octopusdeploy_runbook.restart_cache.id
}

# Snapshot names are unique within a project without regard to case, so a second
# snapshot of the same name is refused rather than quietly renamed. Octopus also
# trims the surrounding whitespace from a name.
resource "octopusdeploy_runbook_snapshot" "monthly_drill" {
  name       = "Cache restart drill"
  project_id = octopusdeploy_project.billing.id
  runbook_id = octopusdeploy_runbook.restart_cache.id
}

# Publishing a snapshot - naming it as the one that runbook triggers and
# 'published' runs use - is a property of the runbook, which carries
# published_runbook_snapshot_id, so it is set there rather than here.
resource "octopusdeploy_runbook" "scheduled_restart" {
  name       = "Scheduled restart"
  project_id = octopusdeploy_project.billing.id

  # Uncomment to publish the snapshot. This cannot be written next to the
  # snapshots above without forming a cycle, because those snapshots already
  # name this runbook.
  # published_runbook_snapshot_id = octopusdeploy_runbook_snapshot.before_upgrade.id
}
