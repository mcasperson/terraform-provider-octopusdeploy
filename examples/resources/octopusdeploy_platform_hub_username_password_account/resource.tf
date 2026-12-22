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

resource "octopusdeploy_platform_hub_username_password_account" "example" {
  name        = "Username-Password Account (OK to Delete)"
  description = "My Username-Password account managed by terraform"
  username    = "myusername"
  password    = "mypassword123"
}
