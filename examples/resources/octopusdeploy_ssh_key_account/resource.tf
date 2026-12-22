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

resource "octopusdeploy_ssh_key_account" "example" {
  name             = "SSH Key Pair Account (OK to Delete)"
  private_key_file = "[private_key_file]"
  username         = "[username]"
}
