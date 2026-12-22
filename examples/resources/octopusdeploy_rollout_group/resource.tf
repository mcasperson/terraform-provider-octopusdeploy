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

resource "octopusdeploy_project_group" "example" {
  name = "Example rollout group project group"
}

resource "octopusdeploy_project" "billing" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example rollout billing project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_project" "payments" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example rollout payments project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "beta" {
  name = "Example rollout beta environment"
}

# A rollout group links the rollout of several feature flags to the same
# audience: the flags that name it in rollout_group_id are rolled out together.
# A group belongs to one project, so changing the project replaces it.
resource "octopusdeploy_rollout_group" "checkout" {
  project_id = octopusdeploy_project.billing.id
  name       = "checkout cohort"
}

# Both flags share the group, so they roll out to the same tenants.
resource "octopusdeploy_feature_flag" "checkout_redesign" {
  project_id       = octopusdeploy_project.billing.id
  name             = "Checkout redesign"
  rollout_group_id = octopusdeploy_rollout_group.checkout.id

  environments = [
    {
      environment_id = octopusdeploy_environment.beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}

resource "octopusdeploy_feature_flag" "new_pricing" {
  project_id       = octopusdeploy_project.billing.id
  name             = "New pricing"
  rollout_group_id = octopusdeploy_rollout_group.checkout.id

  environments = [
    {
      environment_id = octopusdeploy_environment.beta.id
      is_enabled     = true

      phases = [
        {
          name       = "Everyone"
          is_enabled = true

          rules = [
            {
              name = "every tenant"

              conditions = [
                {
                  type       = "percentage-by-tenant"
                  percentage = 100
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}

# Renaming a group keeps its identity and leaves its flags assigned, because the
# membership is held by the flags. Octopus compares names case-insensitively
# within one project, and lets two projects hold a group of the same name.
resource "octopusdeploy_rollout_group" "payments" {
  project_id = octopusdeploy_project.payments.id
  name       = "checkout cohort"
}

# Octopus answers with the flags that use a group, and refuses to delete a group
# any of them still names, so the flags are destroyed before the group.
output "checkout_cohort_flags" {
  value = [for flag in octopusdeploy_rollout_group.checkout.feature_flags : flag.name]
}
