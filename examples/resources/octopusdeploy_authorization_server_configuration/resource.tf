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

# These settings belong to the Octopus Server rather than to a space, so there is
# only one set of them and it always exists: creating this resource writes the
# settings and destroying it leaves them as they are. Any attribute left out of
# the configuration keeps the value the server already holds.
resource "octopusdeploy_authorization_server_configuration" "example" {
  # Set this together with the list below. While it is off, Octopus allows a
  # redirect to any host and the list does nothing, also when it is empty.
  is_redirect_uri_allowlist_enabled = true

  # This applies whether or not the allowlist is enforced. Only "localhost", a
  # 127.0.0.0/8 address and ::1 count as localhost; Octopus refuses a redirect
  # to a spelling that merely reaches the machine, such as http://127.1/ or
  # app.localhost, whatever these settings say.
  allow_loopback_redirect_uris = true

  # Each entry matches exactly that host, not its subdomains. Write the host
  # name only, in lower case, and an international domain in its punycode form,
  # such as xn--bcher-kva.example.
  #
  # The list is written whole, so a host that is left out here is removed. A new
  # instance starts with the first six hosts below; the seventh is a tool of
  # your own. [] allows no host.
  allowed_redirect_uri_idn_hosts = [
    "claude.ai",
    "chatgpt.com",
    "vscode.dev",
    "grok.com",
    "console.x.ai",
    "www.cursor.com",
    "tools.example.com",
  ]
}
