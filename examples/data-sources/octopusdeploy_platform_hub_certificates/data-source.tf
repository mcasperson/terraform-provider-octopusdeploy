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

# every certificate the Platform Hub holds; Platform Hub certificates are system
# wide, so a space does not narrow them
data "octopusdeploy_platform_hub_certificates" "all" {}

# the certificate with exactly this name, which the provider matches itself
# because Octopus matches the name it is given against part of a name, a subject
# or a thumbprint
data "octopusdeploy_platform_hub_certificates" "signing" {
  name = "API signing certificate"
}

# every certificate whose name contains "signing"
data "octopusdeploy_platform_hub_certificates" "partial" {
  partial_name = "signing"
}

# specific certificates by ID
data "octopusdeploy_platform_hub_certificates" "by_id" {
  ids = ["Certificates-12"]
}

# archived certificates, which Octopus leaves out of every query that does not
# ask for them
data "octopusdeploy_platform_hub_certificates" "archived" {
  archived = true
}

output "expiring_certificates" {
  value = [
    for certificate in data.octopusdeploy_platform_hub_certificates.all.platform_hub_certificates :
    certificate.name
    if certificate.is_expired
  ]
}

output "signing_certificate_thumbprint" {
  value = try(data.octopusdeploy_platform_hub_certificates.signing.platform_hub_certificates[0].thumbprint, null)
}
