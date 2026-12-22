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

resource "octopusdeploy_environment" "preview" {
  name = "Checkout preview"
}

resource "octopusdeploy_tenant" "acme" {
  name = "Acme Subscriptions"
}

# A rule-based feature flag. Every project created by current versions of
# Octopus uses rule-based feature flags, so the flag below is the only kind of
# flag such a project accepts.
#
# The phases of an environment are evaluated in order and the first one whose
# rules match decides the value, so the Beta cohort phase has to come before the
# phase that opens the flag up to half of every tenant a week later. Rules within
# a phase are alternatives, and the conditions of a rule all have to match.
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
              name = "Acme on release 2.1.0 or later"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.acme.id]
                },
                {
                  type    = "version-is-at-least"
                  version = "2.1.0"
                }
              ]
            }
          ]
        },
        {
          name       = "Everyone else"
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

# A phase can also open on a date. Octopus reads `enable_at` as a wall-clock
# time in the trigger's time zone, so it carries neither a UTC marker nor an
# offset. The flag stays disabled until the phase activates because the phase
# itself is created with `is_enabled = false`.
resource "octopusdeploy_feature_flag" "new_pricing" {
  project_id = octopusdeploy_project.billing.id
  name       = "New pricing"
  slug       = "new-pricing"

  environments = [
    {
      environment_id = octopusdeploy_environment.preview.id
      is_enabled     = true

      phases = [
        {
          name       = "Preview tenants"
          is_enabled = false

          rules = [
            {
              name = "named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [octopusdeploy_tenant.acme.id]
                }
              ]
            }
          ]

          triggers = [
            {
              type      = "absolute-date"
              enable_at = "2027-06-01T09:30:00"
              timezone  = "UTC"
            }
          ]
        }
      ]
    },
    {
      # An environment without phases is enabled or disabled as a whole, which
      # is what `default_is_enabled` decides.
      environment_id = octopusdeploy_environment.beta.id
      is_enabled     = true
    }
  ]
}
