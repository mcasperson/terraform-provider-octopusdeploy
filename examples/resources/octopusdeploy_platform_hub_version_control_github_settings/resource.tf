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

# The GitHub App connection cannot be created by Terraform: install the Octopus GitHub App and
# connect it in Platform Hub, then supply the ID of that connection.
variable "platform_hub_github_connection_id" {
  type        = string
  description = "The ID of an existing Platform Hub GitHub App connection."
}

# Platform Hub version control settings are a single server-wide configuration:
# declare only one Platform Hub version control settings resource.
resource "octopusdeploy_platform_hub_version_control_github_settings" "example" {
  url                  = "https://github.com/acme/platform-hub.git"
  default_branch       = "main"
  base_path            = ".octopus"
  github_connection_id = var.platform_hub_github_connection_id
}
