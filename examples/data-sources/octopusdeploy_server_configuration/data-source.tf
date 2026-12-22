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

# The one server configuration the instance holds. It is system wide, so a space
# does not narrow it, and Octopus answers with it whether or not anything has ever
# named a URI on the instance: an instance that never has answers with nothing for
# the URI at all, which is where it falls back on its own listen prefixes.
data "octopusdeploy_server_configuration" "current" {}

# What the instance calls itself to the outside world. This is the empty string on
# an instance that has never been given a URI, which is the state to question when
# the links the instance hands out point somewhere nothing expects.
output "server" {
  value = {
    server_uri = data.octopusdeploy_server_configuration.current.server_uri
  }
}

# Whether this instance has ever been told where it is reached from. A link built
# from an instance holding no URI is built from a listen prefix instead, which is
# how an instance behind a load balancer ends up handing out localhost addresses.
output "uri_is_named" {
  value = data.octopusdeploy_server_configuration.current.server_uri != ""
}

# What a link handed out by the instance starts with, which is the URI it holds
# where it holds one and the listen prefix it falls back on where it does not.
# Saying which of the two a link starts with has to name both shapes of the
# setting, so the fallback is only a guess here: the instance keeps its own
# listen prefixes out of this answer.
locals {
  server_uri = data.octopusdeploy_server_configuration.current.server_uri
}

output "links_start_with" {
  value = local.server_uri != "" ? local.server_uri : "a listen prefix of the instance"
}
