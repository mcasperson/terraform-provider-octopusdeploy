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

# The tags the dashboard is filtered by. A tag filter names the tag by its
# canonical name - the name of its tag set and the name of the tag joined with a
# slash - which is the form Octopus reports back, so the two names are composed
# here rather than typed out by hand.
resource "octopusdeploy_tag_set" "data_residency" {
  name   = "Data residency"
  scopes = ["Project"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "apac" {
  color      = "#333333"
  name       = "APAC"
  tag_set_id = octopusdeploy_tag_set.data_residency.id
}

resource "octopusdeploy_project_group" "platforms" {
  name = "Platforms"
}

resource "octopusdeploy_environment" "sydney" {
  name = "Sydney"
}

# Octopus holds one dashboard configuration per space, and it belongs to the user
# who set it, so this resource manages the project dashboard of the user the
# provider authenticates as. It replaces the whole configuration with every
# change, which is why an unwanted filter is left out rather than emptied: a
# filter that is left out is cleared in Octopus just as it is here.
resource "octopusdeploy_dashboard_configuration" "platform_team" {
  # Octopus addresses the configuration of a space by the space itself, so
  # changing this manages the configuration of another space. Leaving it out uses
  # the space the provider is configured with, which Octopus resolves to the
  # default space when the provider names none.
  space_id = "Spaces-1"

  # Show at most twenty of the projects the filters leave, and hide the projects
  # that have no releases in the environments the dashboard shows.
  project_limit          = 20
  hide_inactive_projects = true

  # The ID filters name the entities themselves. Octopus keeps one copy of each
  # filter, so naming the same one twice is rejected before Octopus is asked for
  # it, and an ID it does not hold is stored but ignored by the dashboard.
  included_project_group_ids = [octopusdeploy_project_group.platforms.id]
  included_environment_ids   = [octopusdeploy_environment.sydney.id]

  included_project_tags = ["${octopusdeploy_tag_set.data_residency.name}/${octopusdeploy_tag.apac.name}"]
}
