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

resource "octopusdeploy_environment" "service_fabric_example" {
  name        = "Service Fabric target environment (OK to delete)"
  description = "Environment used by the Azure Service Fabric cluster deployment target examples"
}

# A target name is unique within the space. Octopus answers a target's roles
# alphabetically ignoring case whatever order they are written in, and its
# environment ids by number as the target is created, so write those two lists
# in the order Octopus reports them - roles written any other way leave the plan
# permanently non-empty, and a role name differing only in case from one that
# another target in the space already uses is refused outright.
# Octopus health-checks a target as soon as it is added, so health_status,
# status_summary and has_latest_calamari change shortly after this apply.
#
# security_mode decides which of the credentials below Octopus insists on:
# Unsecure needs none, SecureClientCertificate needs
# server_certificate_thumbprint plus client_certificate_variable, and
# SecureAzureAD needs aad_credential_type = "UserCredential" with both the
# username and the password. A thumbprint is required for either secure mode.
resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "example" {
  certificate_store_location        = "LocalMachine" # Octopus hands a step LocalMachine when this is empty
  certificate_store_name            = "My"           # and the store named My
  client_certificate_variable       = "Service Fabric client certificate"
  connection_endpoint               = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  name                              = "Azure Service Fabric Cluster Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  security_mode                     = "SecureClientCertificate"
  server_certificate_thumbprint     = "9f2b0c1d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b"
  tenanted_deployment_participation = "Untenanted"
}

# An unsecured cluster needs no credential at all, and omitting security_mode
# selects Unsecure.
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "unsecure" {
#   connection_endpoint               = "tcp://onpremcluster.example.local:19000"
#   environments                      = [octopusdeploy_environment.service_fabric_example.id]
#   name                              = "Unsecured Azure Service Fabric Cluster Target (OK to Delete)"
#   roles                             = ["Development Team"]
#   security_mode                     = "Unsecure"
#   tenanted_deployment_participation = "Untenanted"
# }

# Azure AD sign-in. Octopus refuses the ClientCredential type here with
# 'Azure AD Credential Type' must be equal to 'UserCredential'., and refuses
# SecureAzureAD without both a username and a password. The password is
# write-only: Octopus never returns it, so an import cannot read it and
# removing it from the configuration only produces an update that Octopus
# refuses. Octopus trims the name, the endpoint, the thumbprint and the
# certificate settings as it saves them, which leaves a padded value in every
# plan rather than reporting an error.
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "azure_ad" {
#   aad_credential_type               = "UserCredential"
#   aad_user_credential_password      = "service-fabric-password" # read this from a secure store
#   aad_user_credential_username      = "deploy@example.onmicrosoft.com"
#   connection_endpoint               = "https://examplecluster.eastus2.azurefd.net:19000"
#   environments                      = [octopusdeploy_environment.service_fabric_example.id]
#   name                              = "Azure Service Fabric Cluster Target Using Azure AD (OK to Delete)"
#   roles                             = ["Development Team"]
#   security_mode                     = "SecureAzureAD"
#   server_certificate_thumbprint     = "0a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3"
#   tenanted_deployment_participation = "Untenanted"
# }
