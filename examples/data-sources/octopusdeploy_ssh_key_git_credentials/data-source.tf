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

resource "octopusdeploy_ssh_key_git_credential" "deploy" {
  name        = "Deployment repository"
  username    = "git"
  private_key = file("~/.ssh/octopus_deploy_key")
}

# Only credentials that authenticate with an SSH key are returned.
data "octopusdeploy_ssh_key_git_credentials" "deploy" {
  name       = "Deployment repository"
  depends_on = [octopusdeploy_ssh_key_git_credential.deploy]
}

output "deploy_key_fingerprint" {
  value = data.octopusdeploy_ssh_key_git_credentials.deploy.ssh_key_git_credentials[0].private_key_fingerprint
}
