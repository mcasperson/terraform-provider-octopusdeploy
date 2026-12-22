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

# every rollout group of a project; rollout groups are scoped to a project, so
# the project is always required
data "octopusdeploy_rollout_groups" "all" {
  project_id = octopusdeploy_project.billing.id
}

# the group with exactly this name; Octopus compares group names
# case-insensitively, and this filter is applied by the provider because the
# Octopus endpoint only offers a partial name
data "octopusdeploy_rollout_groups" "checkout" {
  project_id = octopusdeploy_project.billing.id
  name       = "checkout cohort"
}

# every group whose name contains "cohort"
data "octopusdeploy_rollout_groups" "cohorts" {
  project_id   = octopusdeploy_project.billing.id
  partial_name = "cohort"
}

# specific groups by ID
data "octopusdeploy_rollout_groups" "by_id" {
  project_id = octopusdeploy_project.billing.id
  ids        = ["RolloutGroups-1", "RolloutGroups-2"]
}

# paging over the groups of a project, which Octopus returns in name order
data "octopusdeploy_rollout_groups" "second_page" {
  project_id = octopusdeploy_project.billing.id
  skip       = 10
  take       = 10
}

# groups in a space other than the one the provider is configured with
data "octopusdeploy_rollout_groups" "other_space" {
  project_id = octopusdeploy_project.billing.id
  space_id   = "Spaces-2"
}

# the flags that use each group, which is what Octopus refuses to delete a
# group out from under
output "group_usage" {
  value = {
    for group in data.octopusdeploy_rollout_groups.all.rollout_groups :
    group.name => [for flag in group.feature_flags : flag.name]
  }
}
