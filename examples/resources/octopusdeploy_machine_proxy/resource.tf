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

resource "octopusdeploy_machine_proxy" "example" {
  host     = "proxy.example.com"
  name     = "Corporate web proxy"
  password = "Password01!"
  port     = 8888
  username = "proxyuser"
}
