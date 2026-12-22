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

# every Platform Hub GCP OpenID Connect account
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "all" {}

# the account with exactly this name
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "workload_identity" {
  name = "Google Cloud workload identity"
}

# specific accounts by ID
data "octopusdeploy_platform_hub_gcp_openid_connect_accounts" "by_id" {
  ids = ["Accounts-1"]
}

output "audience" {
  value = try(data.octopusdeploy_platform_hub_gcp_openid_connect_accounts.workload_identity.platform_hub_gcp_openid_connect_accounts[0].audience, null)
}
