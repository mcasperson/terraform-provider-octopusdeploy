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

resource "octopusdeploy_team" "release_managers" {
  name = "Release managers"
}

resource "octopusdeploy_team" "security_reviewers" {
  name = "Security reviewers"
}

resource "octopusdeploy_environment" "production" {
  name = "Production"
}

# Octopus only accepts an environment in an ID scope when that environment
# belongs to a phase of one of the project's lifecycles, so the project below
# uses the default lifecycle of the space.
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

# A rule addressed by project and environment IDs. Two approvals from the
# Release managers team are required before Billing is deployed to Production.
resource "octopusdeploy_approval_rule" "billing_production" {
  name                         = "Billing production gate"
  description                  = "Two approvals before Billing is deployed to Production"
  tenant_approval_strategy     = "PerRelease"
  deployment_approval_strategy = "PerRelease"
  minimum_approvers_required   = 2
  allow_self_approval          = false
  is_disabled                  = false
  approving_team_ids           = [octopusdeploy_team.release_managers.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.billing.id
      environment_ids = [octopusdeploy_environment.production.id]
    }
  ]
}

# The same kind of rule addressed by tags. Tags are given as
# TagSets-{id}/Tags-{id}, which is the ID of an octopusdeploy_tag; Octopus
# rewrites tag names such as "Criticality/Regulated" into that form. Project
# tags come from a tag set scoped to Project, environment tags from one scoped
# to Environment.
resource "octopusdeploy_tag_set" "criticality" {
  name   = "Criticality"
  scopes = ["Project"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "regulated" {
  color      = "#f48b30"
  name       = "Regulated"
  tag_set_id = octopusdeploy_tag_set.criticality.id
}

resource "octopusdeploy_tag_set" "region" {
  name   = "Region"
  scopes = ["Environment"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "sydney" {
  color      = "#f48b30"
  name       = "Sydney"
  tag_set_id = octopusdeploy_tag_set.region.id
}

resource "octopusdeploy_approval_rule" "regulated_sydney" {
  name                       = "Regulated workloads in Sydney"
  description                = "Three approvals, and no self-approval, for regulated workloads"
  minimum_approvers_required = 3
  allow_self_approval        = false
  approving_team_ids = [
    octopusdeploy_team.release_managers.id,
    octopusdeploy_team.security_reviewers.id
  ]

  tag_scopes = [
    {
      project_tags     = [octopusdeploy_tag.regulated.id]
      environment_tags = [octopusdeploy_tag.sydney.id]
    }
  ]
}

# A disabled rule may be kept without scopes, so it can be prepared ahead of the
# projects it will eventually cover.
resource "octopusdeploy_approval_rule" "future" {
  name                       = "Future scope"
  description                = "Draft rule, not yet scoped"
  is_disabled                = true
  minimum_approvers_required = 1
  approving_user_ids         = [data.octopusdeploy_users.space_admins.users[0].id]
}

data "octopusdeploy_users" "space_admins" {
  filter = "admin"
  take   = 1
}
