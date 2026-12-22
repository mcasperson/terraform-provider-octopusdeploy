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

resource "octopusdeploy_platform_hub_ssh_key_git_credential" "platform" {
  name        = "Platform Hub repository"
  username    = "git"
  private_key = file("~/.ssh/octopus_platform_hub_key")
}

# Only Platform Hub credentials that authenticate with an SSH key are returned.
data "octopusdeploy_platform_hub_ssh_key_git_credentials" "platform" {
  partial_name = "Platform Hub"
  depends_on   = [octopusdeploy_platform_hub_ssh_key_git_credential.platform]
}

output "platform_hub_credential_ids" {
  value = data.octopusdeploy_platform_hub_ssh_key_git_credentials.platform.ssh_key_git_credentials[*].id
}
