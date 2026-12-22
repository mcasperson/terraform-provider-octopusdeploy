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

# Feature flags are scoped to a project, so every query names one.
#
# The collection endpoint only filters by a partial name, which matches any flag
# whose name contains the given text regardless of case. `name` is matched
# exactly by the provider, which is what makes it usable for picking one flag out
# of a project.
data "octopusdeploy_feature_flags" "checkout_redesign" {
  project_id = octopusdeploy_project.billing.id

  # Referring to the resource's name also keeps the read until after the flag
  # has been created, which a literal name would not.
  name = octopusdeploy_feature_flag.checkout_redesign.name
}

output "checkout_redesign_slug" {
  value = data.octopusdeploy_feature_flags.checkout_redesign.feature_flags[0].slug
}

# Every flag in the project whose name contains a word, regardless of case.
data "octopusdeploy_feature_flags" "pricing" {
  project_id = octopusdeploy_project.billing.id

  depends_on = [octopusdeploy_feature_flag.new_pricing]

  partial_name = "pricing"
}

# Specific flags by ID.
data "octopusdeploy_feature_flags" "selected" {
  project_id = octopusdeploy_project.billing.id
  ids        = [octopusdeploy_feature_flag.checkout_redesign.id]
}

# Paging over the flags of a busy project.
data "octopusdeploy_feature_flags" "second_page" {
  project_id = octopusdeploy_project.billing.id

  depends_on = [octopusdeploy_feature_flag.checkout_redesign]

  skip = 10
  take = 10
}

# The phase schedule Octopus has worked out for a flag, which is what tells a
# deployment plan which cohorts are already switched on. A phase that has not
# been given a due date leaves `due_at` null.
output "first_phase_due_at" {
  value = try(
    data.octopusdeploy_feature_flags.checkout_redesign.feature_flags[0].environments[0].phases[0].due_at,
    "not scheduled"
  )
}
