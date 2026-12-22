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

data "octopusdeploy_jira_service_management_integration_configuration" "example" {}

output "jira_service_management_integration_configuration" {
  value = data.octopusdeploy_jira_service_management_integration_configuration.example
}
