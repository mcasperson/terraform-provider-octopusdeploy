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
  partial_name = ""
  skip         = 0
  take         = 1
}

# Rollout groups belong to a project, so the example creates the project it
# reads groups from, together with one group to read back.
resource "octopusdeploy_project_group" "example" {
  name = "Example rollout groups project group"
}

resource "octopusdeploy_project" "billing" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example rollout groups billing project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_rollout_group" "checkout" {
  project_id = octopusdeploy_project.billing.id
  name       = "checkout cohort"
}

# The data sources that filter only by project would otherwise be read before
# the group above exists, and answer empty, so each one waits for the group.

# every rollout group of a project; rollout groups are scoped to a project, so
# the project is always required
data "octopusdeploy_rollout_groups" "all" {
  project_id = octopusdeploy_project.billing.id
  depends_on = [octopusdeploy_rollout_group.checkout]
}

# the group with exactly this name; Octopus compares group names
# case-insensitively, and this filter is applied by the provider because the
# Octopus endpoint only offers a partial name
data "octopusdeploy_rollout_groups" "checkout" {
  project_id = octopusdeploy_project.billing.id
  name       = "checkout cohort"
  depends_on = [octopusdeploy_rollout_group.checkout]
}

# every group whose name contains "cohort"
data "octopusdeploy_rollout_groups" "cohorts" {
  project_id   = octopusdeploy_project.billing.id
  partial_name = "cohort"
  depends_on   = [octopusdeploy_rollout_group.checkout]
}

# specific groups by ID
data "octopusdeploy_rollout_groups" "by_id" {
  project_id = octopusdeploy_project.billing.id
  ids        = [octopusdeploy_rollout_group.checkout.id]
}

# paging over the groups of a project, which Octopus returns in name order
data "octopusdeploy_rollout_groups" "second_page" {
  project_id = octopusdeploy_project.billing.id
  skip       = 10
  take       = 10
  depends_on = [octopusdeploy_rollout_group.checkout]
}

# space_id names the space that holds the project and its groups. Here that is
# the provider's own space, but it can name any space the project lives in.
data "octopusdeploy_rollout_groups" "other_space" {
  project_id = octopusdeploy_project.billing.id
  space_id   = octopusdeploy_rollout_group.checkout.space_id
}

# the flags that use each group, which is what Octopus refuses to delete a
# group out from under
output "group_usage" {
  value = {
    for group in data.octopusdeploy_rollout_groups.all.rollout_groups :
    group.name => [for flag in group.feature_flags : flag.name]
  }
}
