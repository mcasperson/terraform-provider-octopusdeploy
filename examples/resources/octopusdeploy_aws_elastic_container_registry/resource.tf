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

# A registry authenticated with the access key pair of an IAM user. Octopus
# limits a feed name to 44 characters and trims the access key as it stores it,
# so a padded access key ends with "Provider produced inconsistent result after
# apply". It only requires that the region is not empty - it never checks that
# the region exists - and it never reads the secret key back, so an import needs
# one apply to write that secret. Name both keys or neither: an access key with
# no secret key is refused, and dropping the secret from a configuration that
# names an access key clears the stored secret.
#
# Do not set package_acquisition_location_options here. Octopus fixes it for an
# Elastic Container Registry to ExecutionTarget and NotAcquired, because a
# container image cannot be staged on the server.
resource "octopusdeploy_aws_elastic_container_registry" "access_keys" {
  name       = "AWS ECR with access keys"
  region     = "us-east-1"
  access_key = "AKIAIOSFODNN7EXAMPLE"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
}

# The same kind of registry reached with the OpenID Connect token Octopus mints
# for a deployment or a runbook run, which assumes the role named here. The
# subject keys are the claims that token carries and are limited to `space` and
# `feed`, and the session duration is written as a string of seconds. Octopus
# checks neither the role ARN nor the subject keys, and ignores this whole block
# when the registry also names an access key, so use one mode or the other.
resource "octopusdeploy_aws_elastic_container_registry" "oidc" {
  name   = "AWS ECR with OIDC"
  region = "us-east-1"

  oidc_authentication = {
    role_arn         = "arn:aws:iam::123456789012:role/octopus-ecr-pull"
    audience         = "octopus-deploy"
    session_duration = "3600"
    subject_keys     = ["feed", "space"]
  }
}
