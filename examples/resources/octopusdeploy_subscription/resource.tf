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

resource "octopusdeploy_subscription" "example" {
  is_disabled = false
  name        = "Deployment notifications"

  event_notification_subscription = {
    webhook_timeout = "00:00:30"
    webhook_uri     = "https://example.com/octopus-notifications"

    # Only react to changes to deployments; omit the filter to be notified of
    # every event.
    filter = {
      document_types   = ["Deployments"]
      event_categories = ["Created", "Modified"]
    }
  }
}
