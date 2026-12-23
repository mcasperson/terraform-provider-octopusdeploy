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

resource "octopusdeploy_environment" "development" {
  name = "Delivery development (OK to Delete)"
}

resource "octopusdeploy_environment" "testing" {
  name = "Delivery testing (OK to Delete)"
}

resource "octopusdeploy_environment" "production" {
  name = "Delivery production (OK to Delete)"
}

# Reports aggregate deployments into environment groups, so every environment
# that appears in a report must be listed in exactly one group.
resource "octopusdeploy_insights_report" "delivery" {
  name        = "Delivery cadence (OK to Delete)"
  description = "How often each environment receives a deployment"
  tenant_mode = "Untenanted"
  time_zone   = "UTC"

  environment_groups = [
    {
      name            = "Non production"
      environment_ids = [octopusdeploy_environment.development.id, octopusdeploy_environment.testing.id]
    },
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.production.id]
    }
  ]
}

# A report can be narrowed to specific projects, project groups and channels.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "subscriptions" {
  name = "Subscription services (OK to Delete)"
}

resource "octopusdeploy_project" "billing" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Billing portal (OK to Delete)"
  project_group_id = octopusdeploy_project_group.subscriptions.id
}

resource "octopusdeploy_channel" "stable" {
  name       = "Stable"
  project_id = octopusdeploy_project.billing.id
}

resource "octopusdeploy_insights_report" "billing" {
  name              = "Billing deployment cadence (OK to Delete)"
  description       = "Deployment cadence for the billing service, grouped by environment"
  project_ids       = [octopusdeploy_project.billing.id]
  project_group_ids = [octopusdeploy_project_group.subscriptions.id]
  channel_ids       = [octopusdeploy_channel.stable.id]
  tenant_mode       = "TenantedAndUntenanted"
  time_zone         = "GMT Standard Time"

  environment_groups = [
    {
      name            = "All environments"
      environment_ids = [octopusdeploy_environment.production.id]
    }
  ]
}
