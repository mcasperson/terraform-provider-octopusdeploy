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

# The one SMTP configuration the instance holds. It is system wide, so a space
# does not narrow it, and it is reported without its password, which Octopus
# never returns.
data "octopusdeploy_smtp_configuration" "current" {}

# An instance with no mail server configured answers with the same document and a
# null smtp_host, so this is how a configuration is told apart from nothing at
# all.
output "mail_is_configured" {
  value = data.octopusdeploy_smtp_configuration.current.smtp_host != null
}

# The address every alert is sent from, and how Octopus authenticates for it, so
# that a subscription can state the same sender without repeating it.
output "sending_as" {
  value = {
    from            = data.octopusdeploy_smtp_configuration.current.send_email_from
    credential_type = try(data.octopusdeploy_smtp_configuration.current.credentials.credential_type, "None")
    username        = try(data.octopusdeploy_smtp_configuration.current.credentials.username, null)
  }
}
