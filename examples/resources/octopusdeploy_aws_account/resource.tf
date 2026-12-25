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

# Only name, access_key and secret_key are required, but a real account is normally
# scoped, so the example creates the resources the scope attributes name. Octopus
# checks that every environment and tenant ID exists in the account's space, and
# that each tenant tag names a tag that exists in that space.
resource "octopusdeploy_environment" "example" {
  name = "Example AWS deployments (OK to Delete)"
}

resource "octopusdeploy_tag_set" "example" {
  name   = "Example AWS Program (OK to Delete)"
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
  name        = "Example AWS tenant (OK to Delete)"
  tenant_tags = [octopusdeploy_tag.example.canonical_tag_name]
}

# The name must be unique in the space and no longer than 200 characters.
#
# An account without environments can be used in every environment of the space, so
# name the environments to limit it. An empty list does not disable the account.
#
# Octopus does not contact AWS when the account is saved - the credentials are only
# used when a step runs - so a placeholder key pair can be stored before it is
# tested. The secret key is write-only: Octopus never returns it, and it is required
# on every write, so `terraform import` adopts everything else and the first plan
# after the import writes the configured secret back.
resource "octopusdeploy_aws_account" "example" {
  name         = "Example AWS account (OK to Delete)"
  description  = "Access key pair used by the AWS steps in this space."
  access_key   = "AKIAIOSFODNN7EXAMPLE"
  secret_key   = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" # required; get from secure environment/store
  region       = "us-east-2"
  environments = [octopusdeploy_environment.example.id]
  tenants      = [octopusdeploy_tenant.example.id]
  tenant_tags  = [octopusdeploy_tag.example.canonical_tag_name]

  tenanted_deployment_participation = "Tenanted"
}
