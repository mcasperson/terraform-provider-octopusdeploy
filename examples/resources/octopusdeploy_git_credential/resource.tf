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

resource "octopusdeploy_git_credential" "example" {
  description = "Used by the Git triggers and Git-based feeds in this space."
  name        = "GitHub access token"
  password    = "ghp_replace_with_a_real_token"
  username    = "octopus-deploy-bot"

  # Restrict the credential so it can only be used against these repositories.
  repository_restrictions = {
    enabled              = true
    allowed_repositories = ["https://github.com/example-org/sample-application.git"]
  }
}
