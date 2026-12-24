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

# Accounts for the data sources below to find. The data sources only name
# literal filters here, so each one lists depends_on: without it Terraform reads
# them while planning, before these accounts exist, and they answer empty.
resource "octopusdeploy_gcp_openid_connect_account" "data_lake" {
  name     = "GCP data lake"
  audience = "octopus-deploy-data-lake"
}

resource "octopusdeploy_gcp_openid_connect_account" "staging" {
  name     = "GCP staging"
  audience = "octopus-deploy-staging"
}

# A second space, to show the space_id filter. Its task queue is stopped so the
# space can be destroyed while Octopus has health checks queued in it. Octopus
# cannot move an account between spaces, so the account in it is created there.
resource "octopusdeploy_space" "other" {
  name                        = "GCP accounts example space"
  is_task_queue_stopped       = true
  space_managers_team_members = ["Users-1"]
}

resource "octopusdeploy_gcp_openid_connect_account" "other_space" {
  space_id = octopusdeploy_space.other.id
  name     = "GCP other space"
  audience = "octopus-deploy-other"
}

# every GCP OpenID Connect account of the space the provider is pointed at
data "octopusdeploy_gcp_openid_connect_accounts" "all" {
  depends_on = [
    octopusdeploy_gcp_openid_connect_account.data_lake,
    octopusdeploy_gcp_openid_connect_account.staging,
  ]
}

# the accounts of another space
data "octopusdeploy_gcp_openid_connect_accounts" "another_space" {
  space_id   = octopusdeploy_space.other.id
  depends_on = [octopusdeploy_gcp_openid_connect_account.other_space]
}

# the one account with exactly this name, which the provider matches itself
# because Octopus answers a name filter without regard to case
data "octopusdeploy_gcp_openid_connect_accounts" "data_lake" {
  name       = "GCP data lake"
  depends_on = [octopusdeploy_gcp_openid_connect_account.data_lake]
}

# every account whose name contains "gcp"
data "octopusdeploy_gcp_openid_connect_accounts" "gcp" {
  partial_name = "gcp"
  depends_on = [
    octopusdeploy_gcp_openid_connect_account.data_lake,
    octopusdeploy_gcp_openid_connect_account.staging,
  ]
}

# specific accounts by ID
data "octopusdeploy_gcp_openid_connect_accounts" "by_id" {
  ids = [octopusdeploy_gcp_openid_connect_account.staging.id]
}

output "audiences" {
  value = [for account in data.octopusdeploy_gcp_openid_connect_accounts.all.gcp_openid_connect_accounts : account.audience]
}
