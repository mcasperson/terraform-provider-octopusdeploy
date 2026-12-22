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

resource "octopusdeploy_ldap_authentication_configuration" "example" {
  is_enabled        = true
  server            = "ldap.example.com"
  port              = 636
  security_protocol = "SSL"
  connect_username  = "CN=octopus,OU=Service Accounts,DC=example,DC=com"
  connect_password  = "bind-password"
  user_base_dn      = "OU=People,DC=example,DC=com"
  group_base_dn     = "OU=Groups,DC=example,DC=com"
}
