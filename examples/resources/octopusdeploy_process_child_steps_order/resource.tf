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

# Deployment Process with a Child Step and explicit Child Step Order
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example child steps order process group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example child steps order project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process_step" "example" {
  process_id = octopusdeploy_process.example.id
  name       = "Example Step"
  type       = "Octopus.Script"
  properties = {
    "Octopus.Action.TargetRoles" = "role-1"
  }
  execution_properties = {
    "Octopus.Action.Script.ScriptBody" = "Write-Host 'Example Step...'"
  }
}

resource "octopusdeploy_process_child_step" "child_one" {
  process_id = octopusdeploy_process.example.id
  parent_id  = octopusdeploy_process_step.example.id
  name       = "Child One"
  type       = "Octopus.Script"
  execution_properties = {
    "Octopus.Action.Script.ScriptBody" = "Write-Host 'Child 1...'"
  }
}

resource "octopusdeploy_process_child_step" "child_two" {
  process_id = octopusdeploy_process.example.id
  parent_id  = octopusdeploy_process_step.example.id
  name       = "Child Two"
  type       = "Octopus.Script"
  execution_properties = {
    "Octopus.Action.Script.ScriptBody" = "Write-Host 'Child 2...'"
  }
}

# The children run in the order listed here, after the parent step.
# Reversing the list changes the order of execution.
resource "octopusdeploy_process_child_steps_order" "example" {
  process_id = octopusdeploy_process.example.id
  parent_id  = octopusdeploy_process_step.example.id
  children = [
    octopusdeploy_process_child_step.child_one.id,
    octopusdeploy_process_child_step.child_two.id,
  ]
}
