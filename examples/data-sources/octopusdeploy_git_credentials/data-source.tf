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

# A fixture for the data source to find.
resource "octopusdeploy_git_credential" "example" {
  name     = "Example Git credential (OK to Delete)"
  username = "octopus-deploy-bot"
  password = "ghp_replace_with_a_real_token"
}

# The name filter is a partial match, so it finds the credential even though its full name is longer.
# The depends_on makes sure the read happens after the credential exists.
data "octopusdeploy_git_credentials" "example" {
  name = "Example Git credential"
  skip = 0
  take = 10

  depends_on = [octopusdeploy_git_credential.example]
}

output "git_credential_names" {
  value = [for credential in data.octopusdeploy_git_credentials.example.git_credentials : credential.name]
}
