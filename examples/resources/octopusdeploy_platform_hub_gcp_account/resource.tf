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

resource "octopusdeploy_platform_hub_gcp_account" "example" {
  name        = "My GCP Account"
  description = "My GCP account managed by terraform"

  # Octopus base64-decodes this value when it tests the account and reads the
  # result as the service account key file, so the key must be the base64
  # encoding of the key file, not its JSON. For a real key file use
  # filebase64("service-account-key.json").
  json_key = base64encode(jsonencode({
    type       = "service_account"
    project_id = "my-gcp-project"
  }))
}
