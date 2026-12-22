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

# The target logs into the host over SSH using an SSH key account, and belongs
# to an environment, so both are created here rather than referenced by an id
# that only exists on one server.
resource "octopusdeploy_environment" "ssh_connection" {
  name        = "SSH connection target environment (OK to delete)"
  description = "Environment the SSH connection deployment target belongs to"
}

# Octopus never returns the private key, so what is written here is only used
# once; point it at your own key.
resource "octopusdeploy_ssh_key_account" "ssh_connection" {
  name             = "SSH connection target account (OK to delete)"
  private_key_file = "[private_key_file]"
  username         = "octopus"
}

resource "octopusdeploy_ssh_connection_deployment_target" "example" {
  name         = "SSH Connection Deployment Target (OK to Delete)"
  account_id   = octopusdeploy_ssh_key_account.ssh_connection.id
  environments = [octopusdeploy_environment.ssh_connection.id]
  fingerprint  = "00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff"
  host         = "ssh.example.com"
  port         = 22
  roles        = ["Development Team", "System Administrators"]

  # This legacy resource keeps the space on the resource itself, so name the
  # space the provider is configured for; without it the refreshed state never
  # matches the configuration.
  space_id = "Spaces-1"
}
