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

variable "gitlab_application_secret" {
  type      = string
  sensitive = true
}

variable "gitlab_read_token" {
  type      = string
  sensitive = true
}

resource "octopusdeploy_space" "platform" {
  name                 = "Platform"
  space_managers_teams = ["teams-administrators"]
}

# A connection to GitLab.com that the Platform space and Platform Hub can use.
# Octopus checks the read token with GitLab when the connection is saved.
resource "octopusdeploy_gitlab_connection" "gitlab" {
  display_name              = "GitLab.com"
  base_url                  = "https://gitlab.com/"
  application_id            = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
  application_secret        = var.gitlab_application_secret
  read_token                = var.gitlab_read_token
  available_to_space_ids    = [octopusdeploy_space.platform.id]
  available_to_platform_hub = true
}
