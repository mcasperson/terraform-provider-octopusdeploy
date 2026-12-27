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

# A generic OpenID Connect account lets Octopus reach a service that trusts the
# tokens Octopus mints, which exchange for an access token on the deployment's
# behalf without a stored secret. The audience is the value the service accepts,
# and the subject keys are the claims Octopus puts in the token; Octopus stores
# any other key and leaves it out of the token, so only the keys it uses are
# named. This account names no environments, which opens it to every environment
# of the space; the account below limits it to one.
resource "octopusdeploy_generic_oidc_account" "example" {
  name                      = "Generic OpenID Connect Account (OK to Delete)"
  audience                  = "api://default"
  description               = "Reaches the service without storing a secret"
  execution_subject_keys    = ["space", "project"]
  health_subject_keys       = ["space", "target"]
  account_test_subject_keys = ["space"]
  custom_claims             = { team = "site-reliability" }
}

# An account given environment IDs, tenants or tenant tags can only be used by
# the deployments of those environments and tenants. The configuration that
# leaves `tenants` or `tenant_tags` out keeps what Octopus holds; use [] to
# remove them.
resource "octopusdeploy_environment" "example" {
  name = "Generic OIDC example environment"
}

resource "octopusdeploy_generic_oidc_account" "staging_only" {
  name         = "Generic OpenID Connect staging (OK to Delete)"
  audience     = "api://staging"
  environments = [octopusdeploy_environment.example.id]
}
