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

# Octopus only reaches a Git repository over SSH when the host key of the server
# is already known to it, so these register the keys an SSH Git credential needs
# before the credential that uses them is created. A known host is system wide,
# so it belongs to no space.
resource "octopusdeploy_ssh_known_host" "git_server" {
  host       = "git.example.com"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIN3Pc9Q2Xp/wK0IPJCBzR816BfkbRoAuwqn3d9abY2fc"
}

# A host reached on a port other than 22 is written the way a known_hosts file
# writes it, with the host bracketed and the port appended.
resource "octopusdeploy_ssh_known_host" "github_over_https_port" {
  host       = "[ssh.github.com]:443"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
}

# An existing known_hosts file can be registered entry by entry rather than
# transcribed. Blank lines and comments are skipped here because Octopus would
# refuse them.
locals {
  known_hosts = [
    for entry in split("\n", file("${path.module}/known_hosts")) :
    trimspace(entry)
    if trimspace(entry) != "" && !startswith(trimspace(entry), "#")
  ]
}

resource "octopusdeploy_ssh_known_host" "inventory" {
  for_each = { for entry in local.known_hosts : entry => split(" ", entry) }

  host       = each.value[0]
  key_type   = each.value[1]
  public_key = each.value[2]
}

# A host key Octopus already holds - because an administrator added it, or
# because a deployment scanned the host - is adopted rather than duplicated, and
# changing any attribute replaces the known host, because Octopus has no modify
# endpoint for it.
