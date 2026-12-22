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

resource "octopusdeploy_platform_hub_version_control_username_password_settings" "example" {
  url            = "https://github.com/acme/hello-world.git"
  default_branch = "main"
  base_path      = ".octopus"
  username       = "git-user"
  password       = "###########" # get from secure environment/store
}
