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

variable "internal_tls_password" {
  type        = string
  description = "The password protecting the private key of the internal TLS certificate."
}

variable "certificate_file" {
  type        = string
  description = "The current certificate of the rotating pair, named for the month it was issued in."
}

# A Platform Hub certificate belongs to the Platform Hub rather than to a space,
# so it is the certificate a project template or a process template published
# through the Platform Hub refers to, and every space sees the same one.
resource "octopusdeploy_platform_hub_certificate" "signing" {
  name             = "API signing certificate"
  notes            = "Signs the payloads of the payment service webhooks."
  certificate_data = file("${path.module}/certificates/signing.pfx")
}

# An encrypted PKCS#12 needs the password that opens its private key, which is
# why Octopus reports has_private_key only for a certificate it could read.
resource "octopusdeploy_platform_hub_certificate" "tls" {
  name             = "Internal TLS certificate"
  certificate_data = file("${path.module}/certificates/internal.pfx")
  password         = var.internal_tls_password
}

# The PEM text of a certificate is accepted as it is written, which stores the
# certificate without its key, so has_private_key is false for it.
resource "octopusdeploy_platform_hub_certificate" "public_signing_key" {
  name             = "Public signing key"
  certificate_data = file("${path.module}/certificates/signing.crt")
}

# Octopus derives the slug from the name when none is given, and appends a
# number to it when another certificate already uses it. Naming the slug keeps
# the address of the certificate stable while its name changes.
resource "octopusdeploy_platform_hub_certificate" "renewable" {
  name             = "Renewable signing certificate"
  slug             = "renewable-signing"
  certificate_data = file("${path.module}/certificates/renewable.pfx")
}

# Changing certificate_data or password replaces the certificate, because
# Octopus replaces the material of a Platform Hub certificate by creating a
# second certificate linked to the first rather than by editing the one it has.
# Pointing the same resource at the next file in a sequence therefore rotates the
# certificate in place.
resource "octopusdeploy_platform_hub_certificate" "rotating" {
  name             = "Rotating certificate"
  certificate_data = file("${path.module}/certificates/${var.certificate_file}")
}

# Octopus destroys a Platform Hub certificate by archiving it and then deleting
# it, and refuses to delete a certificate that a published template still refers
# to, so a certificate in use outlives the configuration that created it rather
# than breaking the destroy.
resource "octopusdeploy_platform_hub_certificate" "shared" {
  name             = "Certificate shared by two templates"
  certificate_data = file("${path.module}/certificates/shared.pfx")
}
