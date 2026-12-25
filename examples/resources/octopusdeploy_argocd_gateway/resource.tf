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

# An Argo CD gateway is the installation inside a cluster that lets Octopus drive
# an Argo CD instance. Terraform registers the gateway and scopes it to the
# environments it may deploy to; the Kubernetes installation itself is configured
# with the credentials and the identity Octopus hands out here.
resource "octopusdeploy_environment" "production" {
  name = "Argo production (OK to Delete)"
}

resource "octopusdeploy_tenant" "globex" {
  name = "Globex (OK to Delete)"
}

# The client_id is the identity the installation connects with, so it is normally
# generated once and kept: octopusdeploy_argocd_gateway is not the thing that
# installs the gateway, only the registration that authorises it.
resource "octopusdeploy_argocd_gateway" "production" {
  name            = "Production Argo CD (OK to Delete)"
  client_id       = "8f7d2be1-3b0f-4a02-9c1c-0f6d8f4b6d11"
  environment_ids = [octopusdeploy_environment.production.id]
  web_ui_uri      = "https://argocd.example.com"
}

# The credentials the installation needs are answered by the registration, which
# is the only time Octopus reveals them.
output "argo_cd_gateway_token" {
  value     = octopusdeploy_argocd_gateway.production.authentication_token
  sensitive = true
}

output "argo_cd_server_thumbprint" {
  value = octopusdeploy_argocd_gateway.production.certificate_thumbprint
}

# A gateway can be limited to particular tenants. Octopus only accepts them while
# the gateway is being registered, so changing the tenants replaces the gateway and
# its token. With preserve_authentication_token = true the gateway keeps its token.
#
# Always name the environments. A gateway without environments is not disabled: it
# can deploy to every environment of the space. Leaving environment_ids out keeps
# the environments the gateway already has.
resource "octopusdeploy_argocd_gateway" "paid_tenants" {
  name            = "Paid tenants Argo CD (OK to Delete)"
  client_id       = "0f9c8b6d-2a1e-4c3f-9f7b-2d5e4a3b1c9f"
  environment_ids = [octopusdeploy_environment.production.id]
  tenant_ids      = [octopusdeploy_tenant.globex.id]
}

# The same installation can be registered in more than one space. Octopus keeps
# one credential per client ID and shares it between spaces, so the second
# registration asks for the credential of the first with
# preserve_authentication_token, and waits for the first registration to be
# written. Without preserve_authentication_token it would replace the token, and
# disconnect the installation. Only the first registration is answered with a token.
resource "octopusdeploy_space" "reporting" {
  name                 = "Argo CD reporting (OK to Delete)"
  space_managers_teams = ["teams-everyone"]

  # Registering a gateway queues a health check for its space, and Octopus
  # refuses to delete a space that holds a running task. A stopped queue leaves
  # that check queued, so the space goes away with the gateway.
  is_task_queue_stopped = true
}

resource "octopusdeploy_environment" "reporting" {
  name     = "Argo reporting (OK to Delete)"
  space_id = octopusdeploy_space.reporting.id
}

resource "octopusdeploy_argocd_gateway" "production_in_reporting" {
  space_id                      = octopusdeploy_space.reporting.id
  name                          = "Production Argo CD (OK to Delete)"
  client_id                     = "8f7d2be1-3b0f-4a02-9c1c-0f6d8f4b6d11"
  environment_ids               = [octopusdeploy_environment.reporting.id]
  preserve_authentication_token = true

  depends_on = [octopusdeploy_argocd_gateway.production]
}

# The versions Octopus recorded the first time the installation connected are read
# only, and stay null until the gateway installation itself connects. Octopus's own
# health check runs whether or not anything is installed, so health_status,
# health_last_checked and health_check_server_task_id are filled in on their own -
# a gateway nobody has installed is reported as Unavailable.
output "installed_gateway_details" {
  value = octopusdeploy_argocd_gateway.production.install_details
}
