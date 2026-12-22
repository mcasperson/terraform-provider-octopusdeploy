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

data "octopusdeploy_server_nodes" "all" {}

# Nodes register themselves when they start, so the resource adopts one by name.
resource "octopusdeploy_server_node" "example" {
  name                   = data.octopusdeploy_server_nodes.all.server_nodes[0].name
  max_concurrent_tasks   = 10
  is_in_maintenance_mode = false
}
