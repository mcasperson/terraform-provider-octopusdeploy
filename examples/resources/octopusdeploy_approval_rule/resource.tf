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

resource "octopusdeploy_team" "release_engineering" {
  name = "Release engineering (OK to Delete)"
}

resource "octopusdeploy_team" "security_review_board" {
  name = "Security review board (OK to Delete)"
}

resource "octopusdeploy_environment" "payments_production" {
  name = "Payments production (OK to Delete)"
}

# Octopus rejects an approval rule whose ID scope names an environment that is
# not a deployment target of a phase of one of the project's lifecycles, unless
# one of those lifecycles has no phases at all. The project below therefore
# uses the space's default lifecycle, which has no phases and so accepts any
# environment.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "payments" {
  name = "Payments platform (OK to Delete)"
}

resource "octopusdeploy_project" "payments_portal" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Payments portal (OK to Delete)"
  project_group_id = octopusdeploy_project_group.payments.id
}

# A rule addressed by project and environment IDs. Two approvals from the Release
# engineering team are required before the Payments portal is deployed to
# Payments production.
resource "octopusdeploy_approval_rule" "payments_production" {
  name                         = "Payments production gate (OK to Delete)"
  description                  = "Two approvals before the Payments portal is deployed to production"
  tenant_approval_strategy     = "PerRelease"
  deployment_approval_strategy = "PerRelease"
  minimum_approvers_required   = 2
  allow_self_approval          = false
  is_disabled                  = false
  approving_team_ids           = [octopusdeploy_team.release_engineering.id]

  id_scopes = [
    {
      project_id      = octopusdeploy_project.payments_portal.id
      environment_ids = [octopusdeploy_environment.payments_production.id]
    }
  ]
}

# The same kind of rule addressed by tags. Tags are given as
# TagSets-{id}/Tags-{id}, which is the ID of an octopusdeploy_tag; Octopus
# rewrites tag names such as "Workload criticality/Regulated" into that form.
# Project tags come from a tag set scoped to Project, environment tags from one
# scoped to Environment.
resource "octopusdeploy_tag_set" "criticality" {
  name   = "Workload criticality (OK to Delete)"
  scopes = ["Project"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "regulated" {
  color      = "#f48b30"
  name       = "Regulated"
  tag_set_id = octopusdeploy_tag_set.criticality.id
}

resource "octopusdeploy_tag_set" "region" {
  name   = "Deployment region (OK to Delete)"
  scopes = ["Environment"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "sydney" {
  color      = "#f48b30"
  name       = "Sydney"
  tag_set_id = octopusdeploy_tag_set.region.id
}

resource "octopusdeploy_approval_rule" "regulated_sydney" {
  name                       = "Regulated workloads in Sydney (OK to Delete)"
  description                = "Three approvals, and no self-approval, for regulated workloads"
  minimum_approvers_required = 3
  allow_self_approval        = false
  approving_team_ids = [
    octopusdeploy_team.release_engineering.id,
    octopusdeploy_team.security_review_board.id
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
data "octopusdeploy_users" "space_admins" {
  filter = "admin"
  take   = 1
}

resource "octopusdeploy_approval_rule" "future" {
  name                       = "Future scope (OK to Delete)"
  description                = "Draft rule, not yet scoped"
  is_disabled                = true
  minimum_approvers_required = 1
  approving_user_ids         = [data.octopusdeploy_users.space_admins.users[0].id]
}
