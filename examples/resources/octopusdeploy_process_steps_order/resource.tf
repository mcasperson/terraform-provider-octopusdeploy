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

# Deployment Process with explicit Step Order
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example step order group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.example.id
  name             = "Example step order project"
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process_step" "one" {
  process_id = octopusdeploy_process.example.id
  name       = "Step One"
  type       = "Octopus.Script"
  properties = {
    "Octopus.Action.TargetRoles" = "role-one"
  }
  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host 'Step 1...'"
  }
}

resource "octopusdeploy_process_step" "three" {
  process_id = octopusdeploy_process.example.id
  name       = "Step Three"
  type       = "Octopus.Script"
  properties = {
    "Octopus.Action.TargetRoles" = "role-three"
  }
  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host 'Step 3...'"
  }
}

resource "octopusdeploy_process_step" "two" {
  process_id = octopusdeploy_process.example.id
  name       = "Step Two"
  type       = "Octopus.Script"
  properties = {
    "Octopus.Action.TargetRoles" = "role-two"
  }
  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host 'Step 2...'"
  }
}

resource "octopusdeploy_process_steps_order" "example" {
  process_id = octopusdeploy_process.example.id
  steps = [
    octopusdeploy_process_step.one.id,
    octopusdeploy_process_step.two.id,
    octopusdeploy_process_step.three.id,
  ]
}
