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

# The environments, tenants and tenant tags an account is scoped to are named by
# their IDs and canonical tag names, so this example creates them rather than
# quoting IDs that already exist. Octopus checks that every environment and tenant
# ID exists in the account's space and that each tenant tag names a tag that
# exists. It also refuses to delete a tenant or a tag while an account still names
# it, so the account is destroyed before these fixtures.
resource "octopusdeploy_environment" "example" {
  name = "Example AWS OIDC environment (OK to Delete)"
}

resource "octopusdeploy_tag_set" "example" {
  name   = "Example AWS OIDC Program (OK to Delete)"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

# tenant_tags entries are canonical tag names: 'TagSetName/TagName'.
resource "octopusdeploy_tag" "example" {
  color      = "#6e6e6e"
  name       = "Beta"
  tag_set_id = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_tenant" "example" {
  name        = "Example AWS OIDC tenant (OK to Delete)"
  tenant_tags = [octopusdeploy_tag.example.canonical_tag_name]
}

# The name must be unique in the space and no longer than 200 characters: a
# duplicate is refused with 'This account name has already been used. Please
# choose a different name.' Octopus trims surrounding whitespace from the role
# ARN, the region and the session duration, so write those values without any
# padding - a padded value is stored trimmed and then disagrees with the
# configuration in every later plan.
#
# Octopus never contacts AWS when the account is saved. The role ARN only has to
# be non-empty, the region is stored unvalidated, and the subject keys are not
# checked against their documented sets either, so a mistake in any of them only
# fails when a step assumes the role.
#
# Omitting session_duration leaves Octopus's own default of 3600 seconds in force;
# Octopus answers it as text, so it is the one attribute an import cannot read and
# the first plan after an import writes it back.
#
# An account scoped to tenants or tenant tags cannot be Untenanted: Octopus
# rewrites the mode without reporting an error, and the configuration never
# reaches an empty plan.
resource "octopusdeploy_aws_openid_connect_account" "example" {
  name                              = "Example AWS OIDC account (OK to Delete)"
  description                       = "Reaches AWS without storing an access key"
  role_arn                          = "arn:aws:iam::123456789012:role/octopus-example"
  region                            = "us-east-1"
  session_duration                  = 3600
  account_test_subject_keys         = ["space", "type"]
  execution_subject_keys            = ["space", "project"]
  health_subject_keys               = ["space", "type"]
  environments                      = [octopusdeploy_environment.example.id]
  tenants                           = [octopusdeploy_tenant.example.id]
  tenant_tags                       = [octopusdeploy_tag.example.canonical_tag_name]
  tenanted_deployment_participation = "TenantedOrUntenanted"

  # At most ten claims. A claim name may not be a JSON Web Token registered name
  # (iss, sub, aud, exp, nbf, iat, jti) and may not sit in the https://octopus.com
  # namespace, which Octopus reserves for its own claims. A value is a string,
  # which is how a nested object or a list is written - as JSON text.
  custom_claims = {
    "claim1" = "value1"
    "claim2" = "{\"nestedClaim1\":\"value2\",\"nestedClaim2\":\"value3\"}"
    "claim3" = "[\"value4\",\"value5\",\"value6\"]"
  }
}
