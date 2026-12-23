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
resource "octopusdeploy_ssh_known_host" "git_server_custom_port" {
  host       = "[git.example.com]:2222"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIAupiup/wxseHvU4LiKXE0p2p1F5GPk5ZACDxHsIs891"
}

# An existing known_hosts file can be registered entry by entry rather than
# transcribed. Replace the string below with file("${path.module}/known_hosts")
# to read a real one. Blank lines and comments are skipped here because Octopus
# would refuse them, and each entry splits into the three attributes.
locals {
  known_hosts_file = join("\n", [
    "inventory.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIIahzxq7QpAJGnsOJJxoR4gCAfuUjc1KHNzTDnsXkCp7",
    "# a comment, and the blank line after it, are both skipped",
    "",
    "build.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAII3VzuAicESOz+q8jZgY7WGd8vJoHq7YjV+aI4B24vox",
  ])

  known_hosts = [
    for entry in split("\n", local.known_hosts_file) :
    split(" ", trimspace(entry))
    if trimspace(entry) != "" && !startswith(trimspace(entry), "#")
  ]
}

resource "octopusdeploy_ssh_known_host" "inventory" {
  for_each = { for entry in local.known_hosts : join(" ", entry) => entry }

  host       = each.value[0]
  key_type   = each.value[1]
  public_key = each.value[2]
}

# A host key Octopus already holds - because an administrator added it, or
# because a deployment scanned the host - is adopted rather than duplicated, and
# changing any attribute replaces the known host, because Octopus has no modify
# endpoint for it. Destroy deletes the known host even when it was adopted, so
# do not declare a host key that Octopus ships with (such as github.com's), or
# destroying this configuration removes that built-in entry.
