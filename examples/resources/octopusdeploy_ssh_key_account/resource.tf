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

# An SSH key pair account. private_key_file holds the private key itself, so read
# it from a file rather than writing the key into the configuration. Octopus never
# returns the key, so after an import the first plan sends it again.
resource "octopusdeploy_ssh_key_account" "deploy" {
  name             = "Deployment SSH key"
  description      = "Authenticates deployments to the target over SSH"
  username         = "deploy"
  private_key_file = file("~/.ssh/octopus_deploy_key")
}
