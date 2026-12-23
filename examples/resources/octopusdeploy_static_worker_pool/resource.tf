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

resource "octopusdeploy_static_worker_pool" "example" {
  description = "Description for the static worker pool."
  # is_default is left out. Setting it to true makes this pool the space's default, and Octopus
  # refuses to delete the default pool, so terraform destroy would fail. Octopus also refuses to
  # clear is_default on the default pool.
  name       = "Test Static Worker Pool (OK to Delete)"
  sort_order = 5
}
