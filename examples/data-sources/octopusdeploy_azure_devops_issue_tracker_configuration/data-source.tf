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

data "octopusdeploy_azure_devops_issue_tracker_configuration" "example" {}

output "azure_devops_issue_tracker_configuration" {
  value = data.octopusdeploy_azure_devops_issue_tracker_configuration.example
}
