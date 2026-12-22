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

# The password of the account Octopus authenticates as. Octopus never returns
# it, so this configuration is the only place it is held.
variable "smtp_password" {
  type        = string
  description = "The password of the SMTP account Octopus sends mail as."
}

# Octopus sends mail - subscriptions, alerts and the Octopus.Email step - through
# one SMTP configuration, which is system wide, so it belongs to no space and
# every space shares it. Destroying this resource empties that configuration,
# because emptying it is all Octopus offers for the singleton document it stores.
resource "octopusdeploy_smtp_configuration" "alerts" {
  smtp_host       = "smtp.example.com"
  smtp_port       = 587
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  # The wait Octopus allows the server for one message, in milliseconds. Leaving
  # it out lets Octopus use the timeout of the SMTP library it sends mail with.
  timeout = 12000

  credentials = {
    credential_type = "UsernamePassword"
    username        = "octopus"
    password        = var.smtp_password
  }
}

# The other two credential types replace the credentials block rather than
# standing beside it, because the instance has one configuration to hold them.
# Gmail authenticates a workspace as a service account; both Google attributes
# are needed, because Octopus discards a Google credential naming only one of
# them:
#
#   credentials = {
#     credential_type        = "GoogleOAuth"
#     google_audience        = "https://mail.google.com/"
#     google_service_account = "octopus@example-project.iam.gserviceaccount.com"
#   }
#
# Microsoft 365 names the audience, the application and its tenant. The scopes
# are left out because Octopus asks Azure for a default scope without them:
#
#   credentials = {
#     credential_type = "AzureOAuth"
#     azure_audience  = "https://outlook.office365.com/"
#     azure_client_id = "11111111-1111-1111-1111-111111111111"
#     azure_tenant_id = "22222222-2222-2222-2222-222222222222"
#   }
#
# A server that relays without authenticating needs no credentials block at all,
# which also clears whatever credentials the instance already holds.
