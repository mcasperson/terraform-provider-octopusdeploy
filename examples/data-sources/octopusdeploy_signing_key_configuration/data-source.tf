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

# The one signing key configuration the instance holds. It is system wide, so a
# space does not narrow it, and Octopus answers with it whether or not a signing
# key has ever been rotated on the instance.
data "octopusdeploy_signing_key_configuration" "current" {}

# How long the keys signing the tokens this instance mints live for, and where
# the halves a verifier needs to check them are published, so the hosts that
# verify those tokens can be told what to expect and when to refetch.
output "signing_key_rotation" {
  value = {
    expire_after_days           = data.octopusdeploy_signing_key_configuration.current.expire_after_days
    revoke_after_days           = data.octopusdeploy_signing_key_configuration.current.revoke_after_days
    public_key_hosting_location = data.octopusdeploy_signing_key_configuration.current.public_key_hosting_location
  }
}

# Whether the public halves of the signing keys of the instance are published by
# Octopus itself at /.well-known/jwks, which is the only place a verifier can read
# them from when they are hosted internally, and the thing to check first when a
# token this instance minted fails to verify.
output "keys_hosted_by_octopus" {
  value = data.octopusdeploy_signing_key_configuration.current.public_key_hosting_location == "Internal"
}

# When the keys of the instance turn over, which is the sum of the two spans: a
# key keeps verifying what it signed until this many days after it was minted, so
# a verifier holding a cached copy of the keys has at least this long to notice a
# rotation.
output "longest_key_usefulness_days" {
  value = data.octopusdeploy_signing_key_configuration.current.expire_after_days + data.octopusdeploy_signing_key_configuration.current.revoke_after_days
}
