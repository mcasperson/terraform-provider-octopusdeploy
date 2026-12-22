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

# A Google Cloud account in the Platform Hub that authenticates with workload
# identity federation, so no Google Cloud key is stored in Octopus.
resource "octopusdeploy_platform_hub_gcp_openid_connect_account" "example" {
  name                      = "Google Cloud workload identity"
  description               = "Managed by Terraform"
  audience                  = "//iam.googleapis.com/projects/000000000000/locations/global/workloadIdentityPools/octopus/providers/octopus"
  token_lifetime_seconds    = 1800
  execution_subject_keys    = ["space", "project", "environment"]
  health_subject_keys       = ["space", "environment"]
  account_test_subject_keys = ["account"]
  custom_claims = {
    team = "platform"
  }
}
