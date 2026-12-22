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

# An API key belongs to the user it is generated for, so the automation that
# authenticates with it is modelled as a service account first. Octopus lets an
# instance forbid keys for people while always allowing them for the accounts
# automation authenticates as, which is why the account here is a service
# account.
resource "octopusdeploy_user" "ci" {
  display_name  = "Continuous integration"
  email_address = "ci@example.com"
  is_active     = true
  is_service    = true
  username      = "ci"
}

# Octopus gives the value of a key once, when it generates it, so the value is
# read from this resource and never from Octopus again. Everything an author
# leaves out is decided by Octopus: the expiry becomes the default period its
# authentication settings name, and the actor type becomes User.
resource "octopusdeploy_user_api_key" "ci" {
  user_id = octopusdeploy_user.ci.id
  purpose = "Used by the build pipeline to create releases"
  expires = "2027-01-01T00:00:00Z"
}

output "ci_api_key" {
  value     = octopusdeploy_user_api_key.ci.api_key
  sensitive = true
}

# A key whose expiry Octopus chooses carries no expiry here. The expiry Octopus
# settled on is reported back by this resource, and reporting it again in the
# next run - which is what a plan does when the attribute is left out - keeps the
# key rather than replacing it.
resource "octopusdeploy_user_api_key" "nightly" {
  user_id = octopusdeploy_user.ci.id
  purpose = "Used by the nightly deployment runbook"
}

# The purpose, the expiry and the actor type are recorded when Octopus generates
# a key and cannot be amended afterwards, so changing one of them replaces the
# key with a newly generated one, which is how the value the state held stops
# working.
resource "octopusdeploy_user_api_key" "cli" {
  user_id    = octopusdeploy_user.ci.id
  purpose    = "The Octopus CLI on the deployment laptop"
  expires    = "2027-04-01T00:00:00Z"
  actor_type = "User"
}
