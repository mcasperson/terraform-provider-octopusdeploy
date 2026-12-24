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

# The user is created first so the data source has a user to read. The data
# source names the user's ID, so Terraform reads it after the user exists.
resource "octopusdeploy_user" "example" {
  display_name  = "Example data source user"
  email_address = "example.data.source.user@example.org"
  is_active     = true
  is_service    = false
  password      = "###########" # get from secure environment/store; must meet the instance's password policy
  username      = "example-data-source-user"
}

data "octopusdeploy_users" "example" {
  ids  = [octopusdeploy_user.example.id]
  skip = 0
  take = 100
}

output "usernames" {
  value = [for user in data.octopusdeploy_users.example.users : user.username]
}
