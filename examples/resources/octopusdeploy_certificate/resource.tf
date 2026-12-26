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
# which is why it is safe to publish here: nothing trusts it. Octopus parses what
# it is given and reports the thumbprint, subject, issuer, validity dates, serial
# number, signature algorithm and format itself, so none of those are set here.
# Anything it cannot read is refused ("Unable to parse certificate. Please check
# the certificate data and try again."), as is any certificate whose subject
# common name is longer than 64 characters, however it is delivered.
resource "octopusdeploy_certificate" "example" {
  name  = "Example service certificate"
  notes = "Self-signed example certificate, trusted by nothing"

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
# `password` belongs to: `certificate_data` holds the archive base64 encoded, as
# `openssl pkcs12 -export -in cert.pem -inkey key.pem -passout pass:secret | base64`
# writes it. Octopus works the format out of the bytes rather than from
# `certificate_data_format`, and it does not mind two certificates carrying the
# same certificate - they share a thumbprint.
resource "octopusdeploy_certificate" "archive" {
  name     = "Example gateway certificate"
  password = "example-certificate-password"

  certificate_data = trimspace(<<-EOT
    MIIELAIBAzCCA+IGCSqGSIb3DQEHAaCCA9MEggPPMIIDyzCCAoIGCSqGSIb3DQEHBqCC
    AnMwggJvAgEAMIICaAYJKoZIhvcNAQcBMFcGCSqGSIb3DQEFDTBKMCkGCSqGSIb3DQEF
    DDAcBAiVZM28OuqBdQICCAAwDAYIKoZIhvcNAgkFADAdBglghkgBZQMEASoEEHz2Lk3y
    eIzVlp8gF6CON1uAggIAumgni1kWJWwByEM2Ry5W4Z1vcTlKdpfd+eCqiD26SeZ9tSKV
    vvOxBskP4svnUjARP2GctQfJW2zNyKWbqgBHzO/tGNrrfBMOVKfFeffM0122xxOE+/7v
    4bS2gNiCbNsXVf8UhmXjiv8Tz5cuwd+XEnG0eF2SUPQ+wSYnUQRP8zfF9ak3kV7w+VUd
    ncMlhoT31gsfzTKW5+s6/GFF3TJ3T1RXznUfS1fQZFHNDPehWyHXXNropMqEXJXgtPPr
    XHdB0y9SlQyd+mR9/y9rgUgabarO8PZOCjCXPOEmrjP5ICHYix73loQB3ENrnc5I6z/z
    1xJZJbgtS3jlV9PYOOwkfhyjDJh7qOjiNfO6wxkXTKKBDCKlpL7uicXqCvBGyA63XC9t
    j7JzxiPsRmffbbjDE0+HPon5eZrLiaY3bLXnsTVI8Ky3HDu1BQy0SLd9MNts6OaRDztZ
    BOcgrFWDuaj/gxKaUlvyUrqbgJSGvnpVG3FAaX6pGI5bWgkS1cNaOTL58GZHxyxlkSsk
    IMCOKbEBT3mGVHK9YWsdi3All2m74aK1u0oDJvFpjfhuCsMjBzM/LxDfVR7cpGgys1f8
    p1hOyeqBzbEtXbH5ZAm2EYg3qRa34hODwR4N9MJk2JKcpQwR9meRHbx/yeM6U7wQd5DX
    a56ZTmjpqTg61S0J+TZxRtowggFBBgkqhkiG9w0BBwGgggEyBIIBLjCCASowggEmBgsq
    hkiG9w0BDAoBAqCB7zCB7DBXBgkqhkiG9w0BBQ0wSjApBgkqhkiG9w0BBQwwHAQIBIe3
    QbqP1HUCAggAMAwGCCqGSIb3DQIJBQAwHQYJYIZIAWUDBAEqBBDRgfV+nQDreLHECd2L
    LmZlBIGQ1t8ikDIG4OSQPiwDXEKDUEbYwtSCoSZOWs8+QrRSWqsrcIRHJXZk/noO6qlH
    zrvShzXkLHfXBvzyaWLKAmwYnHrnkRY1Hqq9reS+8jZQ1aG6FSER6Ym5AqIyggvb8IHr
    UDM3LjZSL0WOvTz172tNiv97agDQIdMO+u5/XNvzwRfeR0uJrWfDZWRGFQwA/yJJMSUw
    IwYJKoZIhvcNAQkVMRYEFAy44FbZKqPACkYBRGn3KJQycemEMEEwMTANBglghkgBZQME
    AgEFAAQgmHiXStDKsIdgaTa31pfagARrNZJ6SEonqX6vLT9J2CIECGrOremMpLO7AgII
    AA==
    EOT
  )
}

# Changing `certificate_data` replaces the certificate and keeps its ID, so whatever
# uses it gets the new one. Octopus keeps each replaced certificate, with its private
# key, as an archived copy with an ID such as `Certificates-12-r-A1B2C`. Destroying
# the resource deletes these copies too.
#
# Octopus never returns the certificate data or the password. Terraform notices a
# certificate that was replaced in Octopus by its thumbprint, and writes the
# configured one again. The first apply after an import writes it as well. A new
# `password` only works together with a file that is encrypted with it.

# Limiting a certificate. Without `environments`, deployments to every environment can
# use it. Limits that this configuration leaves out stay as they are in Octopus,
# except for `tenant_tags`, which are removed. A certificate with tenants or tenant
# tags cannot be `Untenanted`.
resource "octopusdeploy_environment" "example" {
  name = "Example certificate environment"
}

resource "octopusdeploy_tag_set" "example" {
  name        = "Example certificate tags"
  description = "Tags which pick the tenants a certificate is available to."
  scopes      = ["Tenant"]
  type        = "MultiSelect"
}

resource "octopusdeploy_tag" "example" {
  color       = "#1e47a3"
  description = "Tenants reached over the example network."
  name        = "Remote"
  tag_set_id  = octopusdeploy_tag_set.example.id
}

resource "octopusdeploy_tenant" "example" {
  name = "Example certificate tenant"
}

resource "octopusdeploy_certificate" "scoped" {
  name                              = "Example scoped certificate"
  environments                      = [octopusdeploy_environment.example.id]
  tenants                           = [octopusdeploy_tenant.example.id]
  tenant_tags                       = [octopusdeploy_tag.example.canonical_tag_name]
  tenanted_deployment_participation = "TenantedOrUntenanted"

  certificate_data = octopusdeploy_certificate.example.certificate_data
}
