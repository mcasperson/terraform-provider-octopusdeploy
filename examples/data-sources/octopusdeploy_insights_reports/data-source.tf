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

# Look up a single report by its exact name. The insights report collection
# endpoint exposes no server-side filters, so the provider matches the name
# exactly; a partial name filter is available as partial_name.
data "octopusdeploy_insights_reports" "delivery" {
  name = "Delivery cadence"
}

output "delivery_report_id" {
  value = data.octopusdeploy_insights_reports.delivery.insights_reports[0].id
}

# Find every report whose name contains a word, case-insensitively.
data "octopusdeploy_insights_reports" "deployment" {
  partial_name = "deployment"
}

# Read specific reports by ID.
data "octopusdeploy_insights_reports" "selected" {
  ids = [data.octopusdeploy_insights_reports.delivery.insights_reports[0].id]
}
