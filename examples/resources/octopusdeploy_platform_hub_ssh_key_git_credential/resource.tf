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

# Platform Hub credentials belong to no space. Octopus connects to an SSH remote
# only when it already knows the host's key.
resource "octopusdeploy_ssh_known_host" "github" {
  host       = "github.com"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
}

resource "octopusdeploy_platform_hub_ssh_key_git_credential" "platform" {
  name        = "Platform Hub repository"
  description = "Reads the Platform Hub repository over SSH"
  username    = "git"
  private_key = file("~/.ssh/octopus_platform_hub_key")

  repository_restrictions = {
    enabled = true
    allowed_repositories = [
      "git@github.com:example/platform-hub.git",
    ]
  }

  depends_on = [octopusdeploy_ssh_known_host.github]
}
