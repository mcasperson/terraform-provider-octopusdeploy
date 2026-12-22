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

# Octopus keeps one git commit signing configuration for the whole instance, so
# it belongs to no space, every space shares it, and Octopus signs the commits it
# writes back to version control - the ones it makes when version-controlled
# settings are changed in the web interface - with the key it holds. Destroying
# this resource changes nothing: Octopus offers no way of removing the
# configuration, so the flag and the key written here are what the instance keeps
# until something else writes them.
resource "octopusdeploy_git_commit_signing_configuration" "instance" {
  # Whether Octopus adds a `Co-authored-by` trailer naming the committer to the
  # commits it writes. Octopus requires a value for this flag with every request
  # it accepts, so the provider always writes one: leaving this attribute out
  # writes the flag the instance already holds rather than a value of the
  # provider's own, which is what a configuration writing a key alone, or one
  # imported onto an instance holding a flag of its own, is left with.
  add_co_author_trailer = true

  # The ASCII armored private key Octopus signs with. Octopus reads a signing key
  # out of what it is given, signs something with it to prove it can, and refuses
  # a key it cannot use without changing anything else. The name and email
  # address the key carries become the committer of every commit this instance
  # writes, so they are reported rather than configured.
  #
  # Octopus never reports a private key, so this attribute holds only what was
  # written to it: leaving it out leaves a key of the instance that this resource
  # never wrote exactly where it is, and drops a key this resource wrote. Naming
  # an empty value asks Octopus to drop the key it holds.
  signing_key = file("${path.module}/keys/octopus-signing-key.asc")
}

# What Octopus read out of the key, which is everything it will ever tell of one.
# The key ID is what a Git host matches a signed commit against, and the public
# half of the key comes from GET /api/configuration/git-commit-signing/public-key
# of this instance, so it is the half a Git host has to be given.
output "octopus_committer" {
  value = {
    name            = octopusdeploy_git_commit_signing_configuration.instance.committer_name
    email           = octopusdeploy_git_commit_signing_configuration.instance.committer_email
    key_id          = octopusdeploy_git_commit_signing_configuration.instance.key_id
    algorithm       = octopusdeploy_git_commit_signing_configuration.instance.algorithm
    key_length      = octopusdeploy_git_commit_signing_configuration.instance.key_length
    created         = octopusdeploy_git_commit_signing_configuration.instance.created
    expires         = octopusdeploy_git_commit_signing_configuration.instance.expires
    has_signing_key = octopusdeploy_git_commit_signing_configuration.instance.has_signing_key
  }
}

# A configuration naming no key at all still switches the flag, and leaves a key
# the instance already holds - one made by the web interface, or one that came
# from an import - untouched, because Octopus changes nothing about a key a
# request says nothing about:
#
#   resource "octopusdeploy_git_commit_signing_configuration" "commits" {
#     add_co_author_trailer = false
#   }
#
# An instance that holds no key reports none of the details of one, so a
# configuration of this type on such an instance holds nothing for them:
#
#   committer_name, committer_email, key_id, algorithm, key_length, created and
#   expires are all empty until a key is written.
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for these settings to land in.
