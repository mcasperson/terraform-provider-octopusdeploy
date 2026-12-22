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

resource "octopusdeploy_ssh_connection_deployment_target" "example" {
  name                              = "SSH Connection Deployment Target (OK to Delete)"
  fingerprint                       = "<fingerprint>"
  host                              = "<host>"
  port                              = 22
  environments                      = ["Environments-123", "Environment-321"]
  account_id                        = "Accounts-1"
  roles                             = ["Development Team", "System Administrators"]
}
