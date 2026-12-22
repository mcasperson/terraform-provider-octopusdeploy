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

# Octopus keeps one signing key configuration for the whole instance, so it
# belongs to no space, every space shares it, and it governs the keys Octopus
# signs the tokens it mints for others to verify with: the outbound OpenID
# Connect tokens a workload exchanges for a deployment, the GitHub App
# installation tokens it obtains on your behalf and the Octopus ID dynamic
# registration token. Destroying this resource changes nothing: Octopus offers no
# way of removing the configuration, so the rotation policy written here is what
# the instance keeps until something else writes it.
resource "octopusdeploy_signing_key_configuration" "instance" {
  # How many days a signing key is valid for before Octopus rotates it, which it
  # accepts only between 1 and 365. A rotated key is minted ahead of the expiry of
  # the one it replaces, so a verifier reading the JWKS of the instance picks the
  # new key up before the old one stops signing.
  expire_after_days = 90

  # How many days after a key expires Octopus revokes it, which is how long the
  # tokens that expired key signed keep verifying for afterwards. Leaving a span
  # here longer than the lifetime of the longest token the instance mints is what
  # keeps in-flight verifications working across a rotation.
  revoke_after_days = 90

  # Whether Octopus hosts the public halves of its signing keys itself, which
  # publishes them at /.well-known/jwks of this instance for every verifier to
  # read, or leaves them to be hosted elsewhere, which takes the outbound keys out
  # of the rotation Octopus performs because the customer rotates those themselves
  # and republishes them.
  #
  # Octopus reads a request naming no location as Internal, so the provider always
  # writes one: leaving this attribute out writes the location the instance already
  # holds rather than settling on Internal, which is what a configuration naming
  # only the two day counts, or one imported onto an instance hosting its keys
  # externally, is left with.
  public_key_hosting_location = "Internal"
}

# What the instance currently holds, which is everything this configuration
# reports back: Octopus answers the whole configuration with every read, so
# nothing here is known only to the state.
output "signing_key_rotation" {
  value = {
    expire_after_days           = octopusdeploy_signing_key_configuration.instance.expire_after_days
    revoke_after_days           = octopusdeploy_signing_key_configuration.instance.revoke_after_days
    public_key_hosting_location = octopusdeploy_signing_key_configuration.instance.public_key_hosting_location
  }
}

# A configuration naming nothing at all is still a whole configuration: the
# provider reads the policy the instance holds and writes that back, because
# Octopus requires both day counts with every request it accepts. This is how an
# instance whose policy was set in the web interface is adopted without changing
# it:
#
#   resource "octopusdeploy_signing_key_configuration" "adopted" {}
#
# The two day counts of that configuration then hold whatever the instance was
# holding, which on an instance that has never been configured is the 90 days
# Octopus installs it with.
#
# A host that verifies the tokens this instance mints reads its keys from
# /.well-known/jwks while they are hosted internally, so shortening
# expire_after_days shortens how often that host has to refetch them.
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for these settings to land in.
