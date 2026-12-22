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

# every GCP OpenID Connect account of the space the provider is pointed at
data "octopusdeploy_gcp_openid_connect_accounts" "all" {}

# the accounts of another space
data "octopusdeploy_gcp_openid_connect_accounts" "another_space" {
  space_id = "Spaces-2"
}

# the one account with exactly this name, which the provider matches itself
# because Octopus answers a name filter without regard to case
data "octopusdeploy_gcp_openid_connect_accounts" "data_lake" {
  name = "GCP data lake"
}

# every account whose name contains "gcp"
data "octopusdeploy_gcp_openid_connect_accounts" "gcp" {
  partial_name = "gcp"
}

# specific accounts by ID
data "octopusdeploy_gcp_openid_connect_accounts" "by_id" {
  ids = ["Accounts-24"]
}

output "audiences" {
  value = [for account in data.octopusdeploy_gcp_openid_connect_accounts.all.gcp_openid_connect_accounts : account.audience]
}
