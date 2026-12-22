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

# An OIDC identity belongs to a service account, so the example creates one to
# attach it to. Point `service_account_id` at an existing service account
# instead if you already have one.
resource "octopusdeploy_user" "example" {
  display_name  = "Example CI service account"
  email_address = "example-ci@example.com"
  is_active     = true
  is_service    = true
  username      = "example-ci"
}

resource "octopusdeploy_service_account_oidc_identity" "example" {
  name               = "Example CI identity"
  service_account_id = octopusdeploy_user.example.id
  issuer             = "https://token.actions.githubusercontent.com"
  subject            = "repo:example-org/example-repo:*"

  # The token has to pass every condition; a condition passes when its claim
  # matches any one of its values.
  claim_conditions = [
    {
      claim  = "repository_owner"
      values = ["example-org"]
    },
    {
      claim  = "ref"
      values = ["refs/heads/main"]
    },
  ]
}

# Reads the identity back. A service account can hold more than one identity,
# so `id` names which of them: Octopus rejects the request without it.
data "octopusdeploy_service_account_oidc_identity" "example" {
  service_account_id = octopusdeploy_service_account_oidc_identity.example.service_account_id
  id                 = octopusdeploy_service_account_oidc_identity.example.id
}

output "service_account_oidc_identity" {
  value = {
    id                 = data.octopusdeploy_service_account_oidc_identity.example.id
    name               = data.octopusdeploy_service_account_oidc_identity.example.name
    service_account_id = data.octopusdeploy_service_account_oidc_identity.example.service_account_id
    issuer             = data.octopusdeploy_service_account_oidc_identity.example.issuer
    subject            = data.octopusdeploy_service_account_oidc_identity.example.subject
    audience           = data.octopusdeploy_service_account_oidc_identity.example.audience
    claim_conditions   = data.octopusdeploy_service_account_oidc_identity.example.claim_conditions
  }
}
