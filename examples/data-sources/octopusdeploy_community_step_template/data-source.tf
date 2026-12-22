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

# Searches the copy of the community step template library that this instance
# holds. Every filter is optional, filters combine, and each is matched exactly:
#
#   website = the full address of the entry's page in the community library
#   name    = the name of the entry, character for character
#   id      = the entry's id within this instance, such as "CommunityActionTemplates-12"
#
# With no filter at all, every entry the instance holds is read. The entry's own
# id is in "steps[*].id" - the top level "id" of the data source is not the entry's
# id, and is replaced when the data source is read.
data "octopusdeploy_community_step_template" "example" {
  website = "https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf"
}

# "steps[*].id" is the id that octopusdeploy_community_step_template installs.
resource "octopusdeploy_community_step_template" "example" {
  community_action_template_id = data.octopusdeploy_community_step_template.example.steps[0].id
}

# The other attributes of an entry are read-only descriptions of it, so a library
# entry can also be inspected without installing it:
output "community_step_template_author" {
  value = data.octopusdeploy_community_step_template.example.steps[0].author
}
