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

data "octopusdeploy_server_nodes" "example" {
  partial_name = "Instance"
}

output "node_names" {
  value = [for node in data.octopusdeploy_server_nodes.example.server_nodes : node.name]
}
