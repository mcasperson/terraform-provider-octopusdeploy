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

# Octopus reaches Google Cloud without a stored key when the Google Cloud
# workload identity federation trusts the OpenID Connect token Octopus mints.
# The audience is the value that trust is configured to accept, and the subject
# keys are the claims Google Cloud maps onto the workload it authorises; Octopus
# leaves any other key out of the token, so only the keys it uses are named.
# This account names no environments, which opens it to every environment of
# the space; the second account below limits it to one.
resource "octopusdeploy_gcp_openid_connect_account" "data_lake" {
  name                              = "GCP data lake"
  audience                          = "octopus-deploy-data-lake"
  description                       = "Reaches the data lake without storing a Google Cloud key"
  token_lifetime_seconds            = 1800
  execution_subject_keys            = ["project", "space"]
  health_subject_keys               = ["space", "target"]
  account_test_subject_keys         = ["space"]
  custom_claims                     = { team = "site-reliability" }
  tenanted_deployment_participation = "TenantedOrUntenanted"
}

# An account limited to the deployment targets of particular environments is
# given those environment IDs, which is why this example creates the environment
# it names. An account with no `space_id` belongs to the space the provider is
# configured with; naming another one moves it, and because Octopus has no
# endpoint that moves an account between spaces, changing it replaces the
# account.
resource "octopusdeploy_environment" "staging" {
  name = "GCP OIDC example environment"
}

resource "octopusdeploy_gcp_openid_connect_account" "staging_only" {
  name         = "GCP staging"
  audience     = "octopus-deploy-staging"
  environments = [octopusdeploy_environment.staging.id]
}
