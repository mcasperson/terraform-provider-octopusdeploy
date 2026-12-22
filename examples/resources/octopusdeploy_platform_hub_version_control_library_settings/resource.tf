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

# The Platform Hub Git credential the settings authenticate with.
resource "octopusdeploy_platform_hub_git_credential" "platform_hub" {
  name     = "Platform Hub repository"
  username = "git-user"
  password = "###########" # get from secure environment/store
}

# Platform Hub version control settings are a single server-wide configuration:
# declare only one Platform Hub version control settings resource.
resource "octopusdeploy_platform_hub_version_control_library_settings" "example" {
  url               = "https://github.com/acme/platform-hub.git"
  default_branch    = "main"
  base_path         = ".octopus"
  git_credential_id = octopusdeploy_platform_hub_git_credential.platform_hub.id

  protected_default_branch       = true
  protected_branch_name_patterns = ["release/*"]
}
