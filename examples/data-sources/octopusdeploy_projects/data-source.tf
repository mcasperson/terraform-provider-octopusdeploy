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

# A project must name an existing lifecycle and project group. The default
# lifecycle of the space always exists, so it is read here.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example project"
  project_group_id = octopusdeploy_project_group.example.id
}

# The data source reads back the project created above. cloned_from_project_id
# (which lists the clones of one project) is left out because this project is
# not a clone.
data "octopusdeploy_projects" "example" {
  ids          = [octopusdeploy_project.example.id]
  is_clone     = false
  name         = octopusdeploy_project.example.name
  partial_name = "Example"
  skip         = 0
  take         = 100
  depends_on   = [octopusdeploy_project.example]
}

output "project_names" {
  value = [for project in data.octopusdeploy_projects.example.projects : project.name]
}
