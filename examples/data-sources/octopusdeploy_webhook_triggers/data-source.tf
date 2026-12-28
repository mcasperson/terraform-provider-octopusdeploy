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

# A webhook trigger belongs to a project, so the data source has to name one.
# This example creates the project, the runbook the webhook runs, and the
# webhook trigger itself, then reads them back.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Webhook trigger example group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Webhook trigger example project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Webhook trigger example environment"
}

resource "octopusdeploy_runbook" "example" {
  name       = "Webhook trigger example runbook"
  project_id = octopusdeploy_project.example.id
}

# Replace the placeholder with a shared secret of your own. Whoever calls the
# webhook URL has to present it.
resource "octopusdeploy_webhook_trigger" "secret" {
  name        = "Webhook trigger example secret"
  description = "Runs the example runbook when the webhook is called"
  project_id  = octopusdeploy_project.example.id
  secret      = "replace-with-your-own-shared-secret"

  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.example.id
    target_environment_ids = [octopusdeploy_environment.example.id]
  }
}

# The alternative to a shared secret: incoming requests authenticate with an
# Octopus API key instead.
resource "octopusdeploy_webhook_trigger" "api_key" {
  name            = "Webhook trigger example api key"
  project_id      = octopusdeploy_project.example.id
  require_api_key = true

  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.example.id
    target_environment_ids = [octopusdeploy_environment.example.id]
  }
}

# With no filter beyond the project this returns every webhook trigger the
# project holds, in name order. Narrow it with `name` (exact), `partial_name`,
# `ids`, `skip` and `take`.
data "octopusdeploy_webhook_triggers" "example" {
  project_id = octopusdeploy_project.example.id

  # The data source depends on the project alone, so without this it can be
  # read before the triggers exist and answer with nothing.
  depends_on = [
    octopusdeploy_webhook_trigger.secret,
    octopusdeploy_webhook_trigger.api_key,
  ]
}

# `webhook_id` is the server generated value that appears in the URL which
# invokes the trigger. The secret is never reported: it is write-only, so the
# data source has no attribute for it. A trigger that runs the runbooks of a
# tag instead of naming a runbook reports the tags in `runbook_tags` and an
# empty `runbook_id`; Octopus keeps the two mutually exclusive.
output "webhook_triggers" {
  value = [
    for trigger in data.octopusdeploy_webhook_triggers.example.webhook_triggers : {
      id              = trigger.id
      name            = trigger.name
      webhook_id      = trigger.webhook_id
      require_api_key = trigger.require_api_key
      is_disabled     = trigger.is_disabled
      runbook_id      = trigger.run_runbook_action.runbook_id
      runbook_tags    = trigger.run_runbook_action.runbook_tags
      environment_ids = trigger.run_runbook_action.target_environment_ids
    }
  ]
}
