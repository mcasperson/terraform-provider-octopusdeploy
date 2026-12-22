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

# The user who owns the API key must have authorized the Octopus GitHub App in
# the Octopus portal and administer every listed repository.
resource "octopusdeploy_platform_hub_github_connection" "octo_org" {
  installation_id = "12345678"
  repository_ids  = ["123456789"]
}
