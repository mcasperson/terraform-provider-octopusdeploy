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

resource "octopusdeploy_token_account" "example" {
  name  = "Accounts data source example (OK to Delete)"
  token = "example-token"
}

data "octopusdeploy_accounts" "example" {
  account_type = "Token"
  ids          = [octopusdeploy_token_account.example.id]
  take         = 100

  depends_on = [octopusdeploy_token_account.example]
}