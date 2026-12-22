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
# limits a feed name to 44 characters.
resource "octopusdeploy_aws_elastic_container_registry" "access_keys" {
  name       = "AWS ECR with access keys"
  region     = "us-east-1"
  access_key = "AKIAIOSFODNN7EXAMPLE"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
}

# The same kind of registry reached with the OpenID Connect token Octopus mints,
# which assumes the role named here. The subject keys are the claims that token
# carries and are limited to `space` and `feed`, and the session duration is
# written as a string of seconds.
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
