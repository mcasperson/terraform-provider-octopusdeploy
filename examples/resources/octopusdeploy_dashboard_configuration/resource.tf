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

resource "octopusdeploy_tag_set" "data_residency" {
  name   = "Data residency"
  scopes = ["Project"] # A filter for projects only matches tags that projects can have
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

# Filters the project dashboard of the user who owns the API key of the provider. Other users do not see a difference.
# Filters that are left out are cleared, and destroying the resource clears all of them.
resource "octopusdeploy_dashboard_configuration" "platform_team" {
  space_id = "Spaces-1" # Defaults to the space of the provider

  hide_inactive_projects = true # Hides disabled projects

  # Shows the projects of this group that have this tag, and only this environment
  included_project_group_ids = [octopusdeploy_project_group.platforms.id]
  included_project_tags      = ["${octopusdeploy_tag_set.data_residency.name}/${octopusdeploy_tag.apac.name}"]
  included_environment_ids   = [octopusdeploy_environment.sydney.id]
}
