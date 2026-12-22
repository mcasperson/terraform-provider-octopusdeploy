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

resource "octopusdeploy_platform_hub_aws_account" "example" {
    name        = "My AWS Account"
    description = "My AWS account managed by terraform"
    access_key  = "MY-ACCESS-KEY"
    secret_key  = "my-secret-key"
 }