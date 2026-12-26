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
# choose a different name.' Octopus trims surrounding whitespace from the name,
# the description, the role ARN and the region, and the provider ignores the
# difference.
#
# Octopus never contacts AWS when the account is saved, so a mistake in the role, the
# region, the duration or a subject key is stored. The provider warns about values that
# cannot work. Octopus leaves a subject key that it does not know out of the token, which
# then allows more than the configuration suggests, so compare the keys with the trust
# policy of the role.
#
# An account without environments can be used in every environment. An account without
# tenants and tenant tags cannot be used for any tenant. Tenanted and TenantedOrUntenanted
# are the modes for an account that names tenants or tenant tags; Untenanted is refused.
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
  # namespace, which Octopus reserves for its own claims. A value is a string, so a
  # nested object or a list is written as JSON text. Octopus rewrites a value that is a
  # date and time, such as 2024-01-01T00:00:00Z, so the provider refuses it.
  custom_claims = {
    "claim1" = "value1"
    "claim2" = "{\"nestedClaim1\":\"value2\",\"nestedClaim2\":\"value3\"}"
    "claim3" = "[\"value4\",\"value5\",\"value6\"]"
  }
}
