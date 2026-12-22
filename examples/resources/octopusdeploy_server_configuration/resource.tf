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

# Octopus keeps one server configuration for the whole instance, so it belongs to
# no space, every space shares it, and it holds the single setting of the URI at
# which the instance is reached from outside itself: the address the instance puts
# in front of the links it hands out, and the one external services are pointed at
# when they are told where the instance is. Destroying this resource changes
# nothing: Octopus offers no way of removing the configuration, so the URI written
# here is what the instance keeps until something else writes it.
resource "octopusdeploy_server_configuration" "instance" {
  # The URI of the instance as the outside world reaches it, which is the
  # address behind the links in the notifications the instance sends and the
  # services it issues tokens for. An instance installed without one holds
  # nothing, and answers wherever that URI is needed with the first of its own
  # listen prefixes instead - the localhost one when it listens on localhost
  # alone - so a name written here is what stops that fallback being what
  # everything is handed.
  #
  # Octopus stores the name trimmed of surrounding whitespace and of any trailing
  # slash, and refuses a name it cannot read as a URI, so this resource keeps the
  # URI as it is named here while the instance holds the trimmed URI - which is
  # what a URI written with a trailing slash reads as, and why the data source of
  # the configuration reports the trimmed URI rather than this spelling. An
  # instance refusing a name leaves its URI alone.
  server_uri = "https://octopus.example.com"
}

# What the instance currently holds for itself. Octopus answers the whole
# configuration with every read, so nothing here is known only to the state.
output "server" {
  value = {
    server_uri = octopusdeploy_server_configuration.instance.server_uri
  }
}

# Leaving the attribute out keeps the URI the instance already holds, which is how
# a URI set in the web interface, or by the configure command of the instance, is
# adopted without naming it:
#
#   resource "octopusdeploy_server_configuration" "adopted" {}
#
# Clearing the URI is done by naming nothing for it, which returns the instance to
# the state it is installed in and to answering wherever a URI is needed with one
# of its own listen prefixes:
#
#   resource "octopusdeploy_server_configuration" "cleared" {
#     server_uri = ""
#   }
#
# Two resources of this type in one configuration manage the same document, so
# each one rewrites what the other wrote; one of them per instance is all Octopus
# has for this URI to land in.
#
# The URI of the instance is not the address the API of the provider is asked on:
# that is the address of the provider itself, so changing this one does not move
# where Terraform is talking to.
