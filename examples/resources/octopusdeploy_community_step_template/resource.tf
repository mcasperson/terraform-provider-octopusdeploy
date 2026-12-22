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

# Every Octopus instance keeps its own synchronised copy of the community step
# template library, and each entry in it has an id that is local to that instance,
# such as "CommunityActionTemplates-12". That id - not the GUID in the address of
# the entry on library.octopus.com, which the instance does not recognise - is what
# this resource installs, so the data source is the usual way to find it. The
# entries an instance actually holds are the ones GET /api/communityactiontemplates
# returns; an entry that is not among them leaves "steps" empty and the reference
# below fails with "Invalid index".
data "octopusdeploy_community_step_template" "library_entry" {
  website = "https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf"
}

# Installing writes a read-only step template into the current space. Octopus
# refuses any later edit of it, so everything except the entry being installed and
# the space it is installed into is read back. Installing an entry that is already
# installed in that space is refused; the same entry can be installed in more than
# one space by setting "space_id", which reinstalls it there. Destroying this
# resource uninstalls the step template.
resource "octopusdeploy_community_step_template" "example" {
  community_action_template_id = data.octopusdeploy_community_step_template.library_entry.steps[0].id
}
