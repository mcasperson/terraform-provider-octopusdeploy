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

# A registry authenticated with the access key pair of an IAM user. Name both
# keys. Octopus limits a feed name to 44 characters. It never reads the secret
# key back, so an import needs one apply to write that secret, and it stores the
# secret as it is written: use trimspace() when it comes from file(). It does not
# check that the region exists.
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

# The same kind of registry reached with the OpenID Connect token Octopus issues,
# which assumes the role named here. The subject keys decide what the subject of
# that token names. Only `space` and `feed` have an effect, in lower case. The
# session duration is a string of seconds. Octopus ignores this whole block when
# the registry also names an access key, so use one mode or the other.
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
