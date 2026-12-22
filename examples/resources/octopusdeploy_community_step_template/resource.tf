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

# Installing a community step template adds a read-only step template built
# from the community step template library to the current space.
#
# The octopusdeploy_community_step_template data source searches the copy of
# that library held by the instance, by id, by name, or by the address of the
# template page on library.octopus.com:
#
#   data "octopusdeploy_community_step_template" "library_entry" {
#     website = "https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf"
#   }
#
# and the id to install is its steps[0].id.
resource "octopusdeploy_community_step_template" "example" {
  community_action_template_id = "04a74a00-967d-496a-a966-1acd17fededf"
}
