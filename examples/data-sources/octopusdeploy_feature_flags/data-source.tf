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
  name = "Subscription billing"
}

resource "octopusdeploy_project" "billing" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Subscription checkout"
  project_group_id = octopusdeploy_project_group.payments.id
}

resource "octopusdeploy_environment" "beta" {
  name = "Checkout beta"
}

# The flags the data sources below read. A flag's phases are evaluated in order.
# The second phase starts disabled and is due to activate seven days after the
# first one does, which is what gives it a due date. An enabled phase whose
# trigger has not fired yet is not given one.
resource "octopusdeploy_feature_flag" "checkout_redesign" {
  project_id         = octopusdeploy_project.billing.id
  name               = "Checkout redesign"
  slug               = "checkout-redesign"
  description        = "Rolling the redesigned checkout out tenant by tenant"
  default_is_enabled = false

  environments = [
    {
      environment_id = octopusdeploy_environment.beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Beta cohort"
          is_enabled = true

          rules = [
            {
              name = "half of every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 50
                }
              ]
            }
          ]
        },
        {
          name       = "Everyone else"
          is_enabled = false

          rules = [
            {
              name = "half of every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 50
                }
              ]
            }
          ]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 7
            }
          ]
        }
      ]
    }
  ]
}

resource "octopusdeploy_feature_flag" "new_pricing" {
  project_id         = octopusdeploy_project.billing.id
  name               = "New pricing"
  slug               = "new-pricing"
  default_is_enabled = false

  environments = [
    {
      environment_id = octopusdeploy_environment.beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Preview"
          is_enabled = false

          rules = [
            {
              name = "half of every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 50
                }
              ]
            }
          ]
        }
      ]
    }
  ]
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

# Paging over the flags of the project. Skipping the first flag and taking one
# returns the second flag in the order Octopus lists them.
data "octopusdeploy_feature_flags" "second_page" {
  project_id = octopusdeploy_project.billing.id

  depends_on = [
    octopusdeploy_feature_flag.checkout_redesign,
    octopusdeploy_feature_flag.new_pricing,
  ]

  skip = 1
  take = 1
}

# The phase schedule Octopus has worked out for a flag, which is what tells a
# deployment plan which cohorts are already switched on. A phase that has not
# been given a due date leaves `due_at` null.
output "second_phase_due_at" {
  value = try(
    data.octopusdeploy_feature_flags.checkout_redesign.feature_flags[0].environments[0].phases[1].due_at,
    "not scheduled"
  )
}
