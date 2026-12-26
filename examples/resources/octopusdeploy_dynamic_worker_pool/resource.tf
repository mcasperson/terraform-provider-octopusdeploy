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

# Dynamic worker pools only work in Octopus Cloud, which provides the workers.
resource "octopusdeploy_dynamic_worker_pool" "example" {
  description = "Description for the dynamic worker pool."
  # is_default is left out. With is_default = true, every step of the space that names no
  # worker pool runs on this pool, and terraform destroy fails until another pool is the default.
  name        = "Test Dynamic Worker Pool (OK to Delete)"
  sort_order  = 5
  worker_type = "UbuntuDefault"
}
