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
# keys are the claims Google Cloud maps onto the workload it authorises.
resource "octopusdeploy_gcp_openid_connect_account" "data_lake" {
  name                              = "GCP data lake"
  audience                          = "octopus-deploy-data-lake"
  description                       = "Reaches the data lake without storing a Google Cloud key"
  token_lifetime_seconds            = 1800
  execution_subject_keys            = ["project", "space"]
  health_subject_keys               = ["project"]
  account_test_subject_keys         = ["project"]
  custom_claims                     = { team = "site-reliability" }
  tenanted_deployment_participation = "TenantedOrUntenanted"
}

# An account that only the deployment targets of one space may use, and that is
# limited to particular environments, is created in that space and given those
# environment IDs.
resource "octopusdeploy_environment" "production" {
  name = "Production"
}

resource "octopusdeploy_gcp_openid_connect_account" "production_only" {
  name         = "GCP production"
  audience     = "octopus-deploy-production"
  space_id     = "Spaces-2"
  environments = [octopusdeploy_environment.production.id]
}
