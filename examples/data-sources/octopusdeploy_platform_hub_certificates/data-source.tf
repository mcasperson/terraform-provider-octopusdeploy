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

locals {
  # Throwaway public certificate used to give the data sources something to find.
  # Regenerate it with:
  #   openssl ecparam -name prime256v1 -genkey -noout -out key.pem
  #   openssl req -x509 -key key.pem -out cert.pem -days 365 -subj "/CN=Example signing certificate"
  public_certificate = <<-EOT
    -----BEGIN CERTIFICATE-----
    MIIBojCCAUegAwIBAgIUCDbfhKIK2upNd6L8KRYfhf8/+mkwCgYIKoZIzj0EAwIw
    JjEkMCIGA1UEAwwbRXhhbXBsZSBzaWduaW5nIGNlcnRpZmljYXRlMB4XDTI2MTIy
    MjA2MDYyMloXDTI3MTIyMjA2MDYyMlowJjEkMCIGA1UEAwwbRXhhbXBsZSBzaWdu
    aW5nIGNlcnRpZmljYXRlMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEe6j9w8g9
    l7vAkbGjGLM5pj9HUdu5QoODXv93GrONt2zWSisqc531aM5l2yfY+jcTNp3jrNdq
    yKEHKNuJ0P99I6NTMFEwHQYDVR0OBBYEFEkotQpAedaRFheYUNF3RxY12InKMB8G
    A1UdIwQYMBaAFEkotQpAedaRFheYUNF3RxY12InKMA8GA1UdEwEB/wQFMAMBAf8w
    CgYIKoZIzj0EAwIDSQAwRgIhALMz015RwBgY5Wb/xOARaLVg1Ttygi1+MOEcXpgS
    AIb3AiEA+Y0NbUtXykBWRevatJmqME0rKXl5WQKbxgaFwSAgNuc=
    -----END CERTIFICATE-----
  EOT
}

# A Platform Hub certificate is system wide, so this is the certificate every
# space's published templates see. It exists only to give the data sources below
# something to read.
resource "octopusdeploy_platform_hub_certificate" "signing" {
  name             = "API signing certificate"
  certificate_data = trimspace(local.public_certificate)
}

# every certificate the Platform Hub holds; Platform Hub certificates are system
# wide, so a space does not narrow them. Each read waits for the certificate above
# because a literal filter alone would be read while the plan is made, before the
# certificate exists.
data "octopusdeploy_platform_hub_certificates" "all" {
  depends_on = [octopusdeploy_platform_hub_certificate.signing]
}

# the certificate with exactly this name, which the provider matches itself
# because Octopus matches the name it is given against part of a name, a subject
# or a thumbprint
data "octopusdeploy_platform_hub_certificates" "signing" {
  name       = "API signing certificate"
  depends_on = [octopusdeploy_platform_hub_certificate.signing]
}

# every certificate whose name contains "signing"
data "octopusdeploy_platform_hub_certificates" "partial" {
  partial_name = "signing"
  depends_on   = [octopusdeploy_platform_hub_certificate.signing]
}

# specific certificates by ID
data "octopusdeploy_platform_hub_certificates" "by_id" {
  ids = [octopusdeploy_platform_hub_certificate.signing.id]
}

# archived certificates, which Octopus leaves out of every query that does not
# ask for them. This is empty until a certificate has been replaced, because a
# replacement is what archives the certificate it displaces.
data "octopusdeploy_platform_hub_certificates" "archived" {
  archived   = true
  depends_on = [octopusdeploy_platform_hub_certificate.signing]
}

output "certificate_expiry" {
  value = {
    for certificate in data.octopusdeploy_platform_hub_certificates.all.platform_hub_certificates :
    certificate.name => certificate.not_after
  }
}

output "signing_certificate_thumbprint" {
  value = try(data.octopusdeploy_platform_hub_certificates.signing.platform_hub_certificates[0].thumbprint, null)
}

output "partial_match_count" {
  value = length(data.octopusdeploy_platform_hub_certificates.partial.platform_hub_certificates)
}
