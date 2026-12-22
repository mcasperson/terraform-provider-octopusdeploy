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

# An SSH connection deployment target is a machine Octopus reaches over SSH, so
# the example creates the environment it belongs to and the account it logs in
# with, then reads the target back.
resource "octopusdeploy_environment" "example" {
  name        = "SSH connection example environment"
  description = "The environment the SSH connection target belongs to"
}

# The credentials used to log in. Point this at your own key rather than a path
# that does not exist.
resource "octopusdeploy_ssh_key_account" "example" {
  name             = "SSH connection example account"
  username         = "deploy"
  private_key_file = "/etc/octopus/ssh-deploy-key"
}

resource "octopusdeploy_ssh_connection_deployment_target" "example" {
  name         = "SSH connection example target"
  host         = "192.168.1.100"
  port         = 22
  fingerprint  = "00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff"
  account_id   = octopusdeploy_ssh_key_account.example.id
  environments = [octopusdeploy_environment.example.id]
  roles        = ["ssh"]

  # This legacy resource keeps the space on the resource itself, so name the
  # space the provider is configured for; without it the refreshed state never
  # matches the configuration.
  space_id = "Spaces-1"
}

# Reads the SSH connection targets of the space. An empty `partial_name` matches
# every one of them; `name`, `ids`, `environments`, `roles`, `health_statuses`,
# `thumbprint` and `shell_names` narrow the result, and `skip` and `take` page
# it.
data "octopusdeploy_ssh_connection_deployment_targets" "example" {
  partial_name = "SSH connection example"
  skip         = 0
  take         = 10

  # The read has to wait for the target, or it answers before it exists.
  depends_on = [octopusdeploy_ssh_connection_deployment_target.example]
}

output "ssh_connection_deployment_targets" {
  value = [
    for target in data.octopusdeploy_ssh_connection_deployment_targets.example.ssh_connection_deployment_targets : {
      id           = target.id
      name         = target.name
      host         = target.host
      port         = target.port
      roles        = target.roles
      environments = target.environments
      account_id   = target.account_id
      status       = target.status
      is_disabled  = target.is_disabled
    }
  ]
}
