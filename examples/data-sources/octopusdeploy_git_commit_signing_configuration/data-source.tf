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

# The one git commit signing configuration the instance holds. It is system wide,
# so a space does not narrow it, and Octopus answers with it whether or not a
# signing key has ever been written to it.
data "octopusdeploy_git_commit_signing_configuration" "current" {}

# Whether the commits this instance writes back to version control are signed at
# all, and who they are signed as, so a Git host can be told to expect them. A
# private key is never reported, so what this data source tells of a key is what
# Octopus read from it.
output "commit_signing" {
  value = {
    signed        = data.octopusdeploy_git_commit_signing_configuration.current.has_signing_key
    committer     = data.octopusdeploy_git_commit_signing_configuration.current.committer_name
    email         = data.octopusdeploy_git_commit_signing_configuration.current.committer_email
    key_id        = data.octopusdeploy_git_commit_signing_configuration.current.key_id
    algorithm     = data.octopusdeploy_git_commit_signing_configuration.current.algorithm
    key_length    = data.octopusdeploy_git_commit_signing_configuration.current.key_length
    co_authorised = data.octopusdeploy_git_commit_signing_configuration.current.add_co_author_trailer
  }
}

# When the key of the instance expires, which is null both when the key never
# expires and when there is no key to expire.
output "signing_key_expiry" {
  value = data.octopusdeploy_git_commit_signing_configuration.current.expires
}
