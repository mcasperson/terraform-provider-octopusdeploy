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

resource "octopusdeploy_library_variable_set" "example" {
  description = "Settings shared by every project that includes this variable set."
  name        = "Shared application settings"

  template {
    default_value = "support@example.com"
    help_text     = "The address support requests are sent to."
    label         = "Support email"
    name          = "SupportEmail"
  }

  template {
    default_value = ""
    help_text     = "The connection string the application connects to."
    label         = "Connection string"
    name          = "ConnectionString"

    display_settings = {
      "Octopus.ControlType" = "Sensitive"
    }
  }
}
