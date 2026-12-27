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

# Only name and json_key are required, but a real account is normally scoped, so this example
# creates the resources that the scope attributes name. Octopus checks that every environment
# and tenant ID exists in the space holding the account, refusing a missing one with
# `The following resources were not found: Environments-…`, and that each tenant tag names a
# tag in that space.
resource "octopusdeploy_environment" "example" {
  name = "Example GCP deployments (OK to Delete)"
}

resource "octopusdeploy_tag_set" "example" {
  name   = "Example GCP program (OK to Delete)"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

# tenant_tags entries are canonical tag names: 'TagSetName/TagName'. The tag set has to
# include the Tenant scope.
resource "octopusdeploy_tag" "example" {
  color      = "#6e6e6e"
  name       = "Beta"
  tag_set_id = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_tenant" "example" {
  name        = "Example GCP tenant (OK to Delete)"
  tenant_tags = [octopusdeploy_tag.example.canonical_tag_name]
}

# json_key is the base64 encoding of the Google Cloud service account key file, which is what
# Octopus stores and what the account test decodes. The recommended form is
# filebase64("service-account-key.json"); a raw JSON key is stored too, but every use of the
# account then fails, so the plan warns about a value that is not base64 of a JSON key.
#
# Octopus never returns the key, so an import does not read it, and a key changed in Octopus
# does not show in the plan. With `lifecycle { ignore_changes = [json_key] }` an update keeps
# the key Octopus holds instead of failing with `Json key is required.`
#
# An account without environments can be used in every environment of the space, so name the
# ones that need it. Octopus refuses Tenanted without tenants or tenant tags, and changes an
# Untenanted account that names them to a tenanted mode, so the mode has to follow the lists.
resource "octopusdeploy_gcp_account" "example" {
  name        = "Example GCP account (OK to Delete)"
  description = "Service account used by the GCP steps in this space."
  json_key    = filebase64("service-account-key.json")

  environments                      = [octopusdeploy_environment.example.id]
  tenants                           = [octopusdeploy_tenant.example.id]
  tenant_tags                       = [octopusdeploy_tag.example.canonical_tag_name]
  tenanted_deployment_participation = "Tenanted"
}
