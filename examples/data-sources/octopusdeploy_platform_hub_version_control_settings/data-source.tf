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

# Reads the Platform Hub version control settings, whichever credential type they use.
data "octopusdeploy_platform_hub_version_control_settings" "current" {}

output "platform_hub_repository" {
  value = data.octopusdeploy_platform_hub_version_control_settings.current.url
}

output "platform_hub_credential_type" {
  value = data.octopusdeploy_platform_hub_version_control_settings.current.credential_type
}
