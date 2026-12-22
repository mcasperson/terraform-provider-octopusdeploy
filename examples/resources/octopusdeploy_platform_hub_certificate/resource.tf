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
  # The certificate is the only real input: Octopus reads the subject, issuer,
  # validity dates and key out of it, and reports the format it recognised in
  # certificate_data_format. Either the base64 encoded bytes of a PKCS#12, which
  # carries the private key, or the PEM text of a certificate is accepted.
  #
  # Regenerate this throwaway material with:
  #   openssl ecparam -name prime256v1 -genkey -noout -out key.pem
  #   openssl req -x509 -key key.pem -out cert.pem -days 365 -subj "/CN=Example signing certificate"
  #   openssl pkcs12 -export -inkey key.pem -in cert.pem -out signing.pfx -passout pass:
  #   base64 -w0 signing.pfx
  signing_certificate = "MIIELAIBAzCCA+IGCSqGSIb3DQEHAaCCA9MEggPPMIIDyzCCAoIGCSqGSIb3DQEHBqCCAnMwggJvAgEAMIICaAYJKoZIhvcNAQcBMFcGCSqGSIb3DQEFDTBKMCkGCSqGSIb3DQEFDDAcBAg7t9yWp6BN0gICCAAwDAYIKoZIhvcNAgkFADAdBglghkgBZQMEASoEEBSfDGnI8mm5im+x6iA1cNSAggIAQslOIRGeKSUTPNgCVi8zX5RP1qr0rZdZhkV472Rind/8wVR4g5oH+4XKk0OSJXhuxMkRvhw6VyHskpGAvyAUVCeMgkHm/n3+5uwEUVSSwx06j3noqtbDiaGGk1RgEfJpPB3C+6v7ZDtnsmAQnZ6HZHKwJVppbWZmMCtSxqHRKxuojm4bm1GsYLmHkKTcZttHMzy+39IF92aJ7yxDXg/C4f91M2AnDl1ypBRBvNERCtcMCXkam1+Z3Ije2K8DCa150cXDqkhdHP3mIh3ulUtny3MA12svpvLbWVJJsYsWuZuJC94B9QjX2VeJjpV6RH6nfEDN26WlCRkCBrH77BYt+xJFn4BzCb3eYuAxCKJn8y43xaIVNj2V+D+XLail1ceS/GKtbV3GMjvBEwsHkgtE0SyILKFUkU5k6+VNDVhVr1bWosrrtlLSI5LJq1z9VEN7MRkAvwn0c1Pn5b4NUhIQrbLnNSbe3bNR0/Zxu2YL7nRB7hOlChwIIFZEVGV+7jqYHEfzNUTOVk9pjZyRIQcCg5a0ZC+T0gibJuqIZM2HTAEtufIRDe7Sry2NtsVOViYUocfsdsj3psOViT6uRoARGLjqArjL7LqxY9igeLwX1uUL9luYg8HR/nc+M2HMmuPGKznXPg+8iHfzpydLNMAYgzflSbsfxR3kMb1UmSHlg/UwggFBBgkqhkiG9w0BBwGgggEyBIIBLjCCASowggEmBgsqhkiG9w0BDAoBAqCB7zCB7DBXBgkqhkiG9w0BBQ0wSjApBgkqhkiG9w0BBQwwHAQIGcZ5fm+0DSMCAggAMAwGCCqGSIb3DQIJBQAwHQYJYIZIAWUDBAEqBBBG4b+9Ts0m9nu9c3jI+2NxBIGQA3bnLr70FqVUYJ3Nduz3C56DP5/MZ27L+1BYYqABvtvNRl8NBTWRNK2lLyZ7g0c5FcFV70z3swQG8xfd/u8xNhPrL3Q37BSWHdwtKLGNCCEfyQZkiL7A7sZV3FP9YxtlLzZXgiRHQrRjW8nO8i5Lu1gdQn9Gzlkg0oBwUKd8rH1lyczOJuyJPTdyaNux3/WFMSUwIwYJKoZIhvcNAQkVMRYEFP47lFAsgtAwzm59yaoaauHmQe2vMEEwMTANBglghkgBZQMEAgEFAAQgx1KTDToLU0HJxUeg1Q/zZdRV8t6pX9JLD38nbYnbvoYECKPROuTAqy1MAgIIAA=="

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

# A Platform Hub certificate belongs to the Platform Hub rather than to a space,
# so it is the certificate a project template or a process template published
# through the Platform Hub refers to, and every space sees the same one.
resource "octopusdeploy_platform_hub_certificate" "signing" {
  name             = "API signing certificate"
  notes            = "Signs the payloads of the payment service webhooks."
  certificate_data = local.signing_certificate
}

# A PKCS#12 whose private key is password protected names that password as well,
# and Octopus reports has_private_key only for a certificate whose key it could
# read. Add the following for one exported with
# `openssl pkcs12 -export -passout pass:TerraformExample`:
#
#   password = "TerraformExample"
resource "octopusdeploy_platform_hub_certificate" "tls" {
  name             = "Internal TLS certificate"
  certificate_data = local.signing_certificate
}

# The PEM text of a certificate is accepted as it is written, which stores the
# certificate without its key, so has_private_key is false for it.
resource "octopusdeploy_platform_hub_certificate" "public_signing_key" {
  name             = "Public signing key"
  certificate_data = trimspace(local.public_certificate)
}

# Octopus derives the slug from the name when none is given, and appends a
# number to it when another certificate already uses it. Naming the slug keeps
# the address of the certificate stable while its name changes.
resource "octopusdeploy_platform_hub_certificate" "renewable" {
  name             = "Renewable signing certificate"
  slug             = "renewable-signing"
  certificate_data = local.signing_certificate
}

# Changing certificate_data replaces the certificate, because Octopus replaces
# the material of a Platform Hub certificate by creating a second certificate
# linked to the first rather than by editing the one it has. Pointing the same
# resource at the next certificate in a sequence therefore rotates it in place.
resource "octopusdeploy_platform_hub_certificate" "rotating" {
  name             = "Rotating certificate"
  certificate_data = trimspace(local.public_certificate)
}

# Octopus destroys a Platform Hub certificate by archiving it and then deleting
# it, and refuses to delete a certificate that a published template still refers
# to, so a certificate in use outlives the configuration that created it rather
# than breaking the destroy.
resource "octopusdeploy_platform_hub_certificate" "shared" {
  name             = "Certificate shared by two templates"
  certificate_data = local.signing_certificate
}
