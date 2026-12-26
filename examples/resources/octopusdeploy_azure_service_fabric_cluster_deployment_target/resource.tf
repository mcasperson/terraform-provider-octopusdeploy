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

# The certificate that Octopus shows to the cluster. This is a throwaway
# self-signed one that nothing trusts. It also has to be installed in the
# certificate store of the worker or server that runs the steps.
resource "octopusdeploy_certificate" "service_fabric_example" {
  name = "Service Fabric client certificate (OK to delete)"

  certificate_data = trimspace(<<-EOT
    -----BEGIN CERTIFICATE-----
    MIIBoTCCAUegAwIBAgIUK6L/RsqL9yg9sG4IcH9AwhB/Y8UwCgYIKoZIzj0EAwIw
    JjEkMCIGA1UEAwwbZXhhbXBsZSBvY3RvcHVzIGNlcnRpZmljYXRlMB4XDTI2MTIy
    MjA1MDI1OVoXDTI3MTIyMjA1MDI1OVowJjEkMCIGA1UEAwwbZXhhbXBsZSBvY3Rv
    cHVzIGNlcnRpZmljYXRlMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEkIRblXuo
    AJ8j//bnwfiVRuU5Qe6/YboufMYRf224JvRzSkHr00++2gx3XxFGlQMMXOCBHAmI
    onZiFPI/Ylrut6NTMFEwHQYDVR0OBBYEFHLJvmmIqkXuFWQALb1Mx/sujKipMB8G
    A1UdIwQYMBaAFHLJvmmIqkXuFWQALb1Mx/sujKipMA8GA1UdEwEB/wQFMAMBAf8w
    CgYIKoZIzj0EAwIDSAAwRQIhAOmxoR8Yvq4qPbKvTikHcIIHTzo2Lhb92BFKuczy
    3kEDAiAXnXghwb93Il71V7rMvPhik27pzkC2RQKbfQUBk67IyQ==
    -----END CERTIFICATE-----
    -----BEGIN PRIVATE KEY-----
    MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgJ0ZLomCpDCsex2UH
    3FrcAsY5PwDe2oFmuY6G/VrahsWhRANCAASQhFuVe6gAnyP/9ufB+JVG5TlB7r9h
    ui58xhF/bbgm9HNKQevTT77aDHdfEUaVAwxc4IEcCYiidmIU8j9iWu63
    -----END PRIVATE KEY-----
    EOT
  )
}

# security_mode decides which credentials are required:
#   Unsecure                 none
#   SecureClientCertificate  server_certificate_thumbprint and client_certificate_variable
#   SecureAzureAD            server_certificate_thumbprint, aad_credential_type = "UserCredential",
#                            aad_user_credential_username and aad_user_credential_password
#
# Always name it. Without it, a new target is Unsecure, even with credentials.
#
# Octopus checks the health of a target as soon as it is added, so health_status,
# status_summary and has_latest_calamari change shortly after this apply.
resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "example" {
  name                              = "Azure Service Fabric Cluster Deployment Target (OK to Delete)"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"

  connection_endpoint           = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
  security_mode                 = "SecureClientCertificate"
  server_certificate_thumbprint = "9f2b0c1d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b"

  # The ID of a certificate, not the name of a variable.
  client_certificate_variable = octopusdeploy_certificate.service_fabric_example.id
  certificate_store_location  = "LocalMachine"
  certificate_store_name      = "My"
}

# A cluster without security needs no credentials.
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "unsecure" {
#   name                = "Unsecured Azure Service Fabric Cluster Target (OK to Delete)"
#   environments        = [octopusdeploy_environment.service_fabric_example.id]
#   roles               = ["Development Team"]
#   connection_endpoint = "tcp://onpremcluster.example.local:19000"
#   security_mode       = "Unsecure"
# }

# Sign in with a user of Azure AD.
# variable "service_fabric_password" {
#   type      = string
#   sensitive = true
# }
# resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "azure_ad" {
#   name                          = "Azure Service Fabric Cluster Target Using Azure AD (OK to Delete)"
#   environments                  = [octopusdeploy_environment.service_fabric_example.id]
#   roles                         = ["Development Team"]
#   connection_endpoint           = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
#   security_mode                 = "SecureAzureAD"
#   server_certificate_thumbprint = "0a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3"
#   aad_credential_type           = "UserCredential"
#   aad_user_credential_username  = "deploy@example.onmicrosoft.com"
#   aad_user_credential_password  = var.service_fabric_password
# }
