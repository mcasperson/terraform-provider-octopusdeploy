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
# this resource drops the signing key it wrote and leaves the trailer flag the
# instance holds in place: Octopus offers no way of removing the configuration
# itself, and a key the instance holds that this resource never wrote is left
# alone.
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
  # The key below is a throwaway Ed25519 key made for this example with
  #
  #   gpg --batch --gen-key  # Key-Type: eddsa, Key-Curve: ed25519, %no-protection
  #   gpg --armor --export-secret-keys octopus-signing@example.com
  #
  # so it is safe to publish: it signs nothing that matters. A real one belongs in
  # a secret store, and Octopus never reports a private key back, which is why
  # this attribute holds only what was written to it - leaving it out leaves a key
  # of the instance that this resource never wrote exactly where it is, and drops
  # a key this resource wrote. Naming an empty value, or one of nothing but white
  # space, drops the key it holds. A UTF-8 byte order mark and the white space
  # around the key are removed before it is sent, because Octopus reads a signing
  # key as ASCII and refuses a key either of them hides the `-----BEGIN` line
  # from; a key carrying any other character outside ASCII is refused while
  # planning, because Octopus replaces every character it does not know and the
  # key it stores is corrupted.
  signing_key = trimspace(<<-EOT
    -----BEGIN PGP PRIVATE KEY BLOCK-----

    lFgEayoHbxYJKwYBBAHaRw8BAQdAFaVFn+6tKVa9pi4KWPu8W2Y2zjP2ZoAS5kyL
    VQqBnQoAAQCcF+EtnjzXxOf5Fur7sEJ7ERWTxfVvXiyJaZzsB2/Q9RGgtDtPY3Rv
    cHVzIEV4YW1wbGUgKHNpZ25pbmcga2V5KSA8b2N0b3B1cy1zaWduaW5nQGV4YW1w
    bGUuY29tPoiTBBMWCgA7FiEEarG+TYDH4nin29S/AnqZl+yR4ecFAmsqB28CGyMF
    CwkIBwICIgIGFQoJCAsCBBYCAwECHgcCF4AACgkQAnqZl+yR4ed0+AD/VORVM36G
    gNoFtH7GgLxfm9HiW1EpiXeYhuQyB8dXErAA/2Dz4xccAOnd1uZduyj7PZXig9bb
    k8kaLAe/3Ov+G2kHnFgEayoHbxYJKwYBBAHaRw8BAQdAeg0SB5VVnsFFG0DsmlkG
    Qzhao956dsnE1Q4OHoZU2vwAAQCltlXYPlTGGholCh8jVGis+ILsC0uqOTZhH74Y
    UCj7gA0MiO8EGBYKACAWIQRqsb5NgMfieKfb1L8CepmX7JHh5wUCayoHbwIbIgCB
    CRACepmX7JHh53YgBBkWCgAdFiEExKngt2Mwrtf/hyqt8k+wR7DcXIkFAmsqB28A
    CgkQ8k+wR7DcXIk6DQEA+K/6qxvR/OVOUH3MehvmjJ2cYKNBZRuaDXBCPnIeHGoB
    AOXqlLSewH0SFcN0r6PsE3OrGb+qDvx3CAjSkPNcXaoMWeEA/jyDDPdGRH8wFpg9
    Nj9TeWDJCJc928MS2ZJdeZWbWSduAP0caKWfss+Iy6UHxCE9Is3mZQomhxEk/F6K
    nMpY0oSuAQ==
    =qgCA
    -----END PGP PRIVATE KEY BLOCK-----
    EOT
  )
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
