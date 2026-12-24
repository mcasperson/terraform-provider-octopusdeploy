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

# The reports read below are created here, so this snippet works in a space
# that has none of its own.
resource "octopusdeploy_environment" "development" {
  name = "Delivery development (OK to Delete)"
}

resource "octopusdeploy_environment" "production" {
  name = "Delivery production (OK to Delete)"
}

resource "octopusdeploy_insights_report" "delivery" {
  name        = "Delivery cadence"
  description = "How often each environment receives a deployment"
  tenant_mode = "Untenanted"
  time_zone   = "UTC"

  environment_groups = [
    {
      name            = "Non production"
      environment_ids = [octopusdeploy_environment.development.id]
    },
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.production.id]
    }
  ]
}

resource "octopusdeploy_insights_report" "billing" {
  name        = "Billing deployment cadence (OK to Delete)"
  description = "Deployment cadence for the billing service, grouped by environment"
  tenant_mode = "Untenanted"
  time_zone   = "UTC"

  environment_groups = [
    {
      name            = "Production"
      environment_ids = [octopusdeploy_environment.production.id]
    }
  ]
}

# Look up a single report by its exact name. The insights report collection
# endpoint exposes no server-side filters, so the provider matches the name
# exactly; a partial name filter is available as partial_name.
#
# depends_on makes Terraform read these data sources after the reports above
# exist. Without it they are read during planning, find nothing, and the
# references to insights_reports[0] fail.
data "octopusdeploy_insights_reports" "delivery" {
  name = "Delivery cadence"

  depends_on = [octopusdeploy_insights_report.delivery]
}

output "delivery_report_id" {
  value = data.octopusdeploy_insights_reports.delivery.insights_reports[0].id
}

# Find every report whose name contains a word, case-insensitively.
data "octopusdeploy_insights_reports" "deployment" {
  partial_name = "deployment"

  depends_on = [octopusdeploy_insights_report.billing]
}

# Read specific reports by ID.
data "octopusdeploy_insights_reports" "selected" {
  ids = [octopusdeploy_insights_report.delivery.id]
}
