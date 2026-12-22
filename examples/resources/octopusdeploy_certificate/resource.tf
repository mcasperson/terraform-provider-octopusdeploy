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

# A certificate given as PEM text with its private key, so Octopus reports it as
# holding one. The pair below is a throwaway self-signed certificate made with
#
#   openssl req -x509 -newkey ec:<(openssl ecparam -name prime256v1) -nodes \
#     -keyout key.pem -out cert.pem -days 365 -subj "/CN=example octopus certificate"
#
# which is why it is safe to publish here: nothing trusts it. An unencrypted PEM
# needs no `password`; one is needed only when the data is an encrypted archive,
# as in the PKCS#12 form at the foot of this file. Octopus reads the thumbprint,
# subject, issuer and validity dates out of what it is given and reports them.
resource "octopusdeploy_certificate" "example" {
  name                    = "Example service certificate"
  certificate_data_format = "Pem"
  notes                   = "Self-signed example certificate, trusted by nothing"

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

# The same certificate as a password protected PKCS#12 archive, which is the form
# `password` belongs to. `certificate_data` holds the archive base64 encoded, as
# `openssl pkcs12 -export -in cert.pem -inkey key.pem -passout pass:secret | base64`
# writes it, and `certificate_data_format` says so:
#
#   resource "octopusdeploy_certificate" "pkcs12" {
#     name                    = "Example gateway certificate"
#     certificate_data_format = "Pkcs12"
#     password                = "example-certificate-password"
#     certificate_data        = "<base64 of the .pfx file>"
#   }
#
# Octopus refuses either form when it cannot read a certificate out of it:
#
#   Octopus API error: There was a problem with your request. [Unable to parse
#   certificate. Please check the certificate data and try again.]
