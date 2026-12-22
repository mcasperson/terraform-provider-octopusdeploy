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

resource "octopusdeploy_static_worker_pool" "linux" {
  name = "Linux workers"
}

resource "octopusdeploy_static_worker_pool" "windows" {
  name = "Windows workers"
}

# Worker pools not listed, such as the space's default pool, keep their current
# relative order after the listed ones.
resource "octopusdeploy_worker_pool_sort_order" "default" {
  worker_pool_ids = [
    octopusdeploy_static_worker_pool.linux.id,
    octopusdeploy_static_worker_pool.windows.id,
  ]
}
