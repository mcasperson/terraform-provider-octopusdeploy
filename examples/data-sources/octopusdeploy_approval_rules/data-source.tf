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

# The rule the filters below look for. Octopus refuses a rule that has no
# approvers and an enabled rule that has no scopes, so the example creates the
# team, the project and the environment the rule names.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "approvals" {
  name = "Approvals example group"
}

resource "octopusdeploy_project" "approvals" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Approvals example project"
  project_group_id = octopusdeploy_project_group.approvals.id
}

resource "octopusdeploy_environment" "approvals" {
  name = "Approvals example environment"
}

resource "octopusdeploy_team" "approvals" {
  name = "Approvals example team"
}

resource "octopusdeploy_approval_rule" "production_gate" {
  name                       = "Production gate"
  minimum_approvers_required = 1
  approving_team_ids         = [octopusdeploy_team.approvals.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.approvals.id
      environment_ids = [octopusdeploy_environment.approvals.id]
    }
  ]
}

# The approval rule collection endpoint exposes only a partial name filter, so
# `name` is matched exactly by the provider and `partial_name` is matched
# case-insensitively as a substring. Naming the rule through the resource also
# keeps the read until after the rule has been created.
data "octopusdeploy_approval_rules" "production_gate" {
  name = octopusdeploy_approval_rule.production_gate.name
}

output "production_gate_id" {
  value = data.octopusdeploy_approval_rules.production_gate.approval_rules[0].id
}

# Every rule whose name contains a word, regardless of case.
data "octopusdeploy_approval_rules" "production" {
  partial_name = "production"
  depends_on   = [octopusdeploy_approval_rule.production_gate]

  skip = 0
  take = 10
}

# Specific rules by ID.
data "octopusdeploy_approval_rules" "selected" {
  ids = [octopusdeploy_approval_rule.production_gate.id]
}
