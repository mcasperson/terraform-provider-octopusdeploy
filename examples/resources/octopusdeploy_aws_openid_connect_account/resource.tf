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

# The environments and tenants an account is scoped to are named by their IDs, so
# this example creates them rather than quoting IDs that already exist.
resource "octopusdeploy_environment" "example" {
  name = "AWS OIDC example environment"
}

resource "octopusdeploy_tenant" "example" {
  name = "AWS OIDC example tenant"
}

# Octopus assumes the role named here with the OpenID Connect token it mints, so
# the account stores no access key. The subject keys name the claims carried in
# that token: `space`, `account` and `type` for an account test, and `space`,
# `environment`, `project`, `tenant`, `runbook`, `account` or `type` for a
# deployment. A custom claim is a string, which is how a nested object or a list
# is written - as JSON text.
resource "octopusdeploy_aws_openid_connect_account" "example" {
  name                              = "AWS OIDC account"
  description                       = "Reaches AWS without storing an access key"
  role_arn                          = "arn:aws:iam::123456789012:role/octopus-example"
  region                            = "us-east-1"
  session_duration                  = 3600
  account_test_subject_keys         = ["space", "type"]
  execution_subject_keys            = ["space", "project"]
  health_subject_keys               = ["space", "type"]
  environments                      = [octopusdeploy_environment.example.id]
  tenants                           = [octopusdeploy_tenant.example.id]
  tenanted_deployment_participation = "TenantedOrUntenanted"

  custom_claims = {
    "claim1" = "value1"
    "claim2" = "{\"nestedClaim1\":\"value2\",\"nestedClaim2\":\"value3\"}"
    "claim3" = "[\"value4\",\"value5\",\"value6\"]"
  }
}
