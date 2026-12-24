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

# A variable is owned by a project, so the snippet creates the project that holds it.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example variables data source project group (OK to Delete)"
}

resource "octopusdeploy_project" "example" {
  name             = "Example variables data source project (OK to Delete)"
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_variable" "example" {
  owner_id = octopusdeploy_project.example.id
  type     = "String"
  name     = "Example variable (OK to Delete)"
  value    = "example value"
}

# The variable is looked up by its name and owner. Variable names can repeat under
# different scopes, so an unscoped variable is matched with an empty scope block.
# The lookup must match exactly one variable.
data "octopusdeploy_variables" "example" {
  name     = octopusdeploy_variable.example.name
  owner_id = octopusdeploy_project.example.id
  scope    = [{}]
}

output "variable_value" {
  value = data.octopusdeploy_variables.example.value
}
