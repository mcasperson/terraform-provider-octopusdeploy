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

resource "octopusdeploy_archive_limit_configuration" "example" {
  # These limits are in gigabytes, must be between 1 and 8589934591, and apply to every space;
  # a new Octopus Server starts at 1024 (server) and 1048576 (deployment packages).
  octopus_server_gigabytes     = 100
  deployment_package_gigabytes = 500
}
