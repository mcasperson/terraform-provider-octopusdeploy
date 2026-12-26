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

# Every Octopus instance holds its own copy of the community library, and gives each
# entry an ID that is only valid on that instance, such as "CommunityActionTemplates-12".
# The data source finds that ID by the address of the entry on library.octopus.com.
# When the instance does not hold the entry, "steps" is empty and the reference below
# fails with "Invalid index".
data "octopusdeploy_community_step_template" "library_entry" {
  website = "https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf"
}

# Installs the entry as a read-only step template. A space can hold each entry only once.
# Destroying the resource uninstalls the step template, which Octopus refuses while a
# step uses it.
resource "octopusdeploy_community_step_template" "example" {
  community_action_template_id = data.octopusdeploy_community_step_template.library_entry.steps[0].id

  # The script comes from the community, so review it before it runs in your deployments.
  # With a version, the plan shows the script, unless the entry uses a package, and the
  # apply installs nothing else. This version follows the library: when the library gets a
  # newer one, the next plan shows an upgrade. Use a number instead to stay on the version
  # that you reviewed.
  version = data.octopusdeploy_community_step_template.library_entry.steps[0].version

  # Installs the new entry before it uninstalls the old one, when the entry changes.
  lifecycle {
    create_before_destroy = true
  }
}
