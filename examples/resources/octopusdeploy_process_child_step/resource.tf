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

# Deployment Process with a Child Step
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_environment" "development" {
  name = "Example child step development"
}

resource "octopusdeploy_environment" "production" {
  name = "Example child step production"
}

resource "octopusdeploy_project_group" "example" {
  name = "Example child step group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.example.id
  name             = "Example child step project"
}

resource "octopusdeploy_channel" "example" {
  name       = "Example child step channel"
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process_step" "parent" {
  process_id = octopusdeploy_process.example.id
  name       = "Parent step"
  properties = {
    "Octopus.Action.TargetRoles" = "role-1"
  }
  type = "Octopus.Manual"
  execution_properties = {
    "Octopus.Action.RunOnServer"                       = "True"
    "Octopus.Action.Manual.Instructions"               = "Approve before executing child steps"
    "Octopus.Action.Manual.BlockConcurrentDeployments" = "True"
    "Octopus.Action.Manual.ResponsibleTeamIds"         = "teams-managers"
  }
}

resource "octopusdeploy_process_child_step" "run_script" {
  process_id = octopusdeploy_process.example.id
  parent_id  = octopusdeploy_process_step.parent.id
  name       = "Run My Script"
  type       = "Octopus.Script"
  # A child step either targets environments or excludes them, never both
  environments = [octopusdeploy_environment.development.id]
  channels     = [octopusdeploy_channel.example.id]
  notes        = "Child script example"
  execution_properties = {
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = <<-EOT
      Write-Host "Executing child step after approval..."
    EOT
  }
}
