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
  json_key = jsonencode({
    type       = "service_account"
    project_id = "my-gcp-project"
  })
}
