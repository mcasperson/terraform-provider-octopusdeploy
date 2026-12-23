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

resource "octopusdeploy_user" "example" {
  display_name  = "Bob Smith"
  email_address = "bob.smith@example.com"
  is_active     = true
  is_service    = false
  password      = "###########" # get from secure environment/store; must meet the instance's password policy
  username      = "[username]"

  # The "Octopus ID" identity can only be added when that identity provider is enabled on the
  # instance. Octopus rejects it with "Logins for 'Octopus ID' can't be added or changed" otherwise,
  # so the identity is left out here. Uncomment it once the provider is enabled.
  # identity {
  #   provider = "Octopus ID"
  #   claim {
  #     name                 = "email"
  #     is_identifying_claim = true
  #     value                = "bob.smith@example.com"
  #   }
  #   claim {
  #     name                 = "dn"
  #     is_identifying_claim = false
  #     value                = "Bob Smith"
  #   }
  # }
}
