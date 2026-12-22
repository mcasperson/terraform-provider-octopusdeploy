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

# Octopus connects to an SSH remote only when it already knows the host's key,
# and it refuses to restrict a credential to a host it does not know.
resource "octopusdeploy_ssh_known_host" "github" {
  host       = "github.com"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
}

# A credential that authenticates with an unencrypted private key. Read the key
# from a file rather than writing it into the configuration.
resource "octopusdeploy_ssh_key_git_credential" "deploy" {
  name        = "Deployment repository"
  description = "Reads the deployment repository over SSH"
  username    = "git"
  key_name    = "deploy key"
  private_key = file("~/.ssh/octopus_deploy_key")

  repository_restrictions = {
    enabled = true
    allowed_repositories = [
      "git@github.com:example/deployments.git",
    ]
  }

  depends_on = [octopusdeploy_ssh_known_host.github]
}

# An encrypted key is decrypted with its passphrase when Octopus receives it.
variable "deploy_key_passphrase" {
  type      = string
  sensitive = true
}

resource "octopusdeploy_ssh_key_git_credential" "encrypted" {
  name        = "Encrypted deploy key"
  private_key = file("~/.ssh/octopus_deploy_key_encrypted")
  passphrase  = var.deploy_key_passphrase
}
