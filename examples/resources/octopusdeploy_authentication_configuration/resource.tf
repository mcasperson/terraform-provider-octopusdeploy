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

# These settings belong to the Octopus Server rather than to a space, so there is
# only one set of them and it always exists: creating this resource writes the
# settings and destroying it leaves them as they are. Any attribute left out of
# the configuration keeps the value the server already holds, so a setting is
# only back at its default once it has been written back.
resource "octopusdeploy_authentication_configuration" "example" {
  # The timeout is at least 300 seconds, and the maximum duration may never be
  # shorter than the timeout.
  session_timeout_in_seconds          = 3600
  maximum_session_duration_in_seconds = 86400

  # The default expiry may not exceed the maximum, and the maximum may not
  # exceed 1096 days.
  api_key_default_expiry_days = 90
  api_key_max_expiry_days     = 180

  # Octopus keeps the order it is given, and [] clears the list. A blank entry
  # is refused, because Octopus discards blank entries as it saves the list.
  trusted_redirect_urls = ["https://octopus.example.com"]

  # Only a self-hosted Octopus Server may change the issuer URL of the OIDC
  # tokens it issues; Octopus Cloud refuses.
  # oidc_configuration_settings = {
  #   oidc_issuer_url = "https://sso.example.com"
  # }
}
