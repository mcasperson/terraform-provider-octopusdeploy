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

# a known host for the reads below to find. Known hosts are system wide, so the
# resource belongs to no space.
resource "octopusdeploy_ssh_known_host" "git_server" {
  host       = "git.example.com"
  key_type   = "ssh-ed25519"
  public_key = "AAAAC3NzaC1lZDI1NTE5AAAAIN3Pc9Q2Xp/wK0IPJCBzR816BfkbRoAuwqn3d9abY2fc"
}

# every known host the instance holds; known hosts are system wide, so a space
# does not narrow them. The reads below name the known host above in depends_on
# because a read with literal filters alone would run before it exists.
data "octopusdeploy_ssh_known_hosts" "all" {
  depends_on = [octopusdeploy_ssh_known_host.git_server]
}

# the known host for exactly this host, which the provider matches itself
# because Octopus only answers with hosts containing the value it is given
data "octopusdeploy_ssh_known_hosts" "git_server" {
  host       = "git.example.com"
  depends_on = [octopusdeploy_ssh_known_host.git_server]
}

# every known host whose host contains "example"
data "octopusdeploy_ssh_known_hosts" "example" {
  partial_name = "example"
  depends_on   = [octopusdeploy_ssh_known_host.git_server]
}

# specific known hosts by ID. The ID comes from the resource, rather than a
# literal, because Octopus allocates IDs and they differ between instances.
data "octopusdeploy_ssh_known_hosts" "by_id" {
  ids = [octopusdeploy_ssh_known_host.git_server.id]
}

output "ed25519_hosts" {
  value = [for known_host in data.octopusdeploy_ssh_known_hosts.all.ssh_known_hosts : known_host.host if known_host.key_type == "ssh-ed25519"]
}
