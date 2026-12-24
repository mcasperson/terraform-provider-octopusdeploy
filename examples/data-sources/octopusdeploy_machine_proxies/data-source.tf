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
  name     = "Example machine proxy"
  password = "Password01!"
  port     = 8888
  username = "proxyuser"
}

# The filter names the proxy created above, and depends_on makes sure the
# read happens after it exists. Without depends_on, the read runs during
# planning and can return an empty list.
data "octopusdeploy_machine_proxies" "example" {
  partial_name = "Example machine proxy"
  skip         = 0
  take         = 10

  depends_on = [octopusdeploy_machine_proxy.example]
}

output "machine_proxy_names" {
  value = [for proxy in data.octopusdeploy_machine_proxies.example.machine_proxies : proxy.name]
}
