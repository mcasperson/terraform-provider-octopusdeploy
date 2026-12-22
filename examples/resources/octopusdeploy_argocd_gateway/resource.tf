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
#
# The client_id is the identity the installation connects with, so it is normally
# generated once and kept: octopusdeploy_argocd_gateway is not the thing that
# installs the gateway, only the registration that authorises it.
resource "octopusdeploy_argocd_gateway" "production" {
  name            = "Production Argo CD"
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

# A gateway can be limited to particular tenants, which Octopus only accepts
# while the gateway is being registered. Changing the tenants therefore replaces
# the registration, and preserve_authentication_token keeps the credential the
# running installation uses so that the replacement does not disconnect it.
resource "octopusdeploy_argocd_gateway" "paid_tenants" {
  name                          = "Paid tenants Argo CD"
  client_id                     = "0f9c8b6d-2a1e-4c3f-9f7b-2d5e4a3b1c9f"
  environment_ids               = [octopusdeploy_environment.production.id]
  tenant_ids                    = [octopusdeploy_tenant.acme.id]
  preserve_authentication_token = true
}

# The same installation can be registered in more than one space. Only the first
# registration is answered with a token.
resource "octopusdeploy_argocd_gateway" "production_in_another_space" {
  space_id                      = octopusdeploy_space.reporting.id
  name                          = "Production Argo CD"
  client_id                     = "8f7d2be1-3b0f-4a02-9c1c-0f6d8f4b6d11"
  environment_ids               = [octopusdeploy_environment.reporting.id]
  preserve_authentication_token = true
}

# The versions Octopus recorded the first time the installation connected, and the
# health it has since reported, are read only.
output "installed_gateway_version" {
  value = octopusdeploy_argocd_gateway.production.install_details.gateway_version
}
