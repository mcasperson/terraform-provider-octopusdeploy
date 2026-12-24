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

# A Platform Hub GCP OpenID Connect account for the data sources below to find.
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

# Every Platform Hub GCP OpenID Connect account. The depends_on makes each read
# wait for the account above, so the results include it.
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "all" {
  depends_on = [octopusdeploy_platform_hub_gcp_openid_connect_account.example]
}

# The account with exactly this name
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "workload_identity" {
  name       = octopusdeploy_platform_hub_gcp_openid_connect_account.example.name
  depends_on = [octopusdeploy_platform_hub_gcp_openid_connect_account.example]
}

# Specific accounts by ID
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "by_id" {
  ids        = [octopusdeploy_platform_hub_gcp_openid_connect_account.example.id]
  depends_on = [octopusdeploy_platform_hub_gcp_openid_connect_account.example]
}

output "audience" {
  value = try(data.octopusdeploy_platform_hub_gcp_openid_connect_accounts.workload_identity.platform_hub_gcp_openid_connect_accounts[0].audience, null)
}
