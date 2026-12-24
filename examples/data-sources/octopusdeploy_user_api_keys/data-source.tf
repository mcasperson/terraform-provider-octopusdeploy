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

# the fixtures the data sources read: a service account holding two keys, one
# of which expires before the date the output below compares against
resource "octopusdeploy_user" "ci" {
  display_name  = "Continuous integration"
  email_address = "ci@example.com"
  is_active     = true
  is_service    = true
  username      = "ci"
}

resource "octopusdeploy_user_api_key" "ci" {
  user_id = octopusdeploy_user.ci.id
  purpose = "Used by the build pipeline to create releases"
  expires = "2027-01-01T00:00:00Z"
}

resource "octopusdeploy_user_api_key" "nightly" {
  user_id = octopusdeploy_user.ci.id
  purpose = "Used by the nightly deployment runbook"
}

# every key a user holds; keys belong to a user rather than to a space, so the
# user is what narrows the list. The data sources that name no key ID depend on
# the keys, or Terraform reads them before the keys exist and answers nothing.
data "octopusdeploy_user_api_keys" "for_ci" {
  user_id    = octopusdeploy_user.ci.id
  depends_on = [octopusdeploy_user_api_key.ci, octopusdeploy_user_api_key.nightly]
}

# the key whose purpose is exactly this text, which the provider matches itself
# because Octopus only answers with keys whose purpose contains the value it is
# given
data "octopusdeploy_user_api_keys" "nightly" {
  user_id    = octopusdeploy_user.ci.id
  purpose    = "Used by the nightly deployment runbook"
  depends_on = [octopusdeploy_user_api_key.nightly]
}

# every key of the user whose purpose contains "pipeline"
data "octopusdeploy_user_api_keys" "pipeline" {
  user_id      = octopusdeploy_user.ci.id
  partial_name = "pipeline"
  depends_on   = [octopusdeploy_user_api_key.ci]
}

# specific keys by ID
data "octopusdeploy_user_api_keys" "by_id" {
  user_id = octopusdeploy_user.ci.id
  ids     = [octopusdeploy_user_api_key.ci.id]
}

# which of the keys of a user are still usable, which is what the expiry and the
# hint are for: Octopus never reports the value of a key once it has generated
# it, so a data source can name a key without revealing it
output "expiring_soon" {
  value = [
    for key in data.octopusdeploy_user_api_keys.for_ci.user_api_keys : {
      id      = key.id
      purpose = key.purpose
      hint    = key.hint
      expires = key.expires
    }
    if key.expires != null && timecmp(key.expires, "2027-06-01T00:00:00Z") < 0
  ]
}
