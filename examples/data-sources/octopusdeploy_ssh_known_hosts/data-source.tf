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

# every known host the instance holds; known hosts are system wide, so a space
# does not narrow them
data "octopusdeploy_ssh_known_hosts" "all" {}

# the known host for exactly this host, which the provider matches itself
# because Octopus only answers with hosts containing the value it is given
data "octopusdeploy_ssh_known_hosts" "git_server" {
  host = "git.example.com"
}

# every known host whose host contains "example"
data "octopusdeploy_ssh_known_hosts" "example" {
  partial_name = "example"
}

# specific known hosts by ID
data "octopusdeploy_ssh_known_hosts" "by_id" {
  ids = ["SshKnownHosts-12"]
}

output "ed25519_hosts" {
  value = [for known_host in data.octopusdeploy_ssh_known_hosts.all.ssh_known_hosts : known_host.host if known_host.key_type == "ssh-ed25519"]
}
