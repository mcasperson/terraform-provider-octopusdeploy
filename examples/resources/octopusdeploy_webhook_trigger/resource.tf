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

# Every Octopus Deploy instance has a Default Lifecycle.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example webhook trigger group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example webhook trigger project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Example webhook trigger environment"
}

# The trigger runs this runbook, so the project needs one.
resource "octopusdeploy_runbook" "example" {
  description       = "Restarts the service that hosts the application."
  environment_scope = "Specified"
  environments      = [octopusdeploy_environment.example.id]
  name              = "Restart service"
  project_id        = octopusdeploy_project.example.id

  retention_policy_with_strategy {
    quantity_to_keep = 10
    strategy         = "Count"
    unit             = "Items"
  }
}

# Callers authenticate by sending the secret in the 'X-Octopus-Webhook-Secret' header.
resource "octopusdeploy_webhook_trigger" "my_trigger" {
  name        = "My webhook trigger"
  space_id    = "Spaces-1"
  description = "Runs a runbook when the webhook is called"
  project_id  = octopusdeploy_project.example.id
  secret      = "secret"

  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.example.id
    target_environment_ids = [octopusdeploy_environment.example.id]
  }
}

# Authenticate with an Octopus API key instead of a shared secret
resource "octopusdeploy_webhook_trigger" "my_api_key_trigger" {
  name            = "My API key webhook trigger"
  space_id        = "Spaces-1"
  description     = "Runs a runbook when the webhook is called"
  project_id      = octopusdeploy_project.example.id
  require_api_key = true

  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.example.id
    target_environment_ids = [octopusdeploy_environment.example.id]
  }
}
