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

# A worker needs a machine policy, at least one static worker pool and the
# account it logs into the SSH host with, so all three are created here.
resource "octopusdeploy_machine_policy" "ssh_workers" {
  name = "SSH connection worker policy (OK to delete)"
}

resource "octopusdeploy_static_worker_pool" "ssh_workers" {
  name        = "SSH connection workers (OK to delete)"
  description = "Pools the SSH connection worker examples belong to"
}

resource "octopusdeploy_static_worker_pool" "ssh_workers_secondary" {
  name        = "SSH connection backup workers (OK to delete)"
  description = "Second pool, to show a worker that belongs to more than one"
}

resource "octopusdeploy_machine_proxy" "ssh_workers" {
  host     = "proxy.example.com"
  name     = "SSH connection worker proxy (OK to delete)"
  password = "Password01!"
  port     = 8888
  username = "proxyuser"
}

# Octopus never returns the private key, so what is written here is only used
# once; point it at your own key.
resource "octopusdeploy_ssh_key_account" "ssh_workers" {
  name             = "SSH connection worker account (OK to delete)"
  private_key_file = "[private_key_file]"
  username         = "octopus"
}

resource "octopusdeploy_ssh_connection_worker" "minimum" {
  name              = "ssh-connection-worker"
  account_id        = octopusdeploy_ssh_key_account.ssh_workers.id
  dotnet_platform   = "linux-x64"
  fingerprint       = "00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff"
  host              = "ssh.example.com"
  machine_policy_id = octopusdeploy_machine_policy.ssh_workers.id
  port              = 22
  worker_pool_ids   = [octopusdeploy_static_worker_pool.ssh_workers.id]
}

resource "octopusdeploy_ssh_connection_worker" "optionals" {
  name              = "ssh-connection-worker-optional"
  account_id        = octopusdeploy_ssh_key_account.ssh_workers.id
  dotnet_platform   = "linux-x64"
  fingerprint       = "00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff"
  host              = "ssh.example.com"
  machine_policy_id = octopusdeploy_machine_policy.ssh_workers.id
  port              = 22
  worker_pool_ids = [
    octopusdeploy_static_worker_pool.ssh_workers.id,
    octopusdeploy_static_worker_pool.ssh_workers_secondary.id,
  ]

  # connect through a proxy rather than directly, and leave the worker out of
  # deployments until it is ready
  is_disabled = true
  proxy_id    = octopusdeploy_machine_proxy.ssh_workers.id
}
