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

# Example of a Deployment Process with three steps and an explicit Step Order
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

# The built-in community feed, which the package step below draws its package from
data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example deployment process group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example deployment process project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "development" {
  name = "Example deployment process development"
}

resource "octopusdeploy_environment" "production" {
  name = "Example deployment process production"
}

resource "octopusdeploy_channel" "example" {
  name       = "Example deployment process channel"
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process_step" "run_script" {
  # Run script step
  process_id = octopusdeploy_process.example.id
  name       = "Run My Script"
  properties = {
    "Octopus.Action.MaxParallelism" = "2"
    "Octopus.Action.TargetRoles"    = "role-1,role-2"
  }
  type = "Octopus.Script"
  # A step either targets environments or excludes them, never both
  environments = [octopusdeploy_environment.development.id]
  channels     = [octopusdeploy_channel.example.id]
  notes        = "Script example"
  execution_properties = {
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = <<-EOT
      Write-Host "Executing step..."
    EOT
  }
}

resource "octopusdeploy_process_step" "approval" {
  # Manual intervention
  process_id = octopusdeploy_process.example.id
  name       = "Approve deployment"
  type       = "Octopus.Manual"
  execution_properties = {
    "Octopus.Action.RunOnServer"                       = "True"
    "Octopus.Action.Manual.Instructions"               = "Example of manual blocking step"
    "Octopus.Action.Manual.BlockConcurrentDeployments" = "True"
    "Octopus.Action.Manual.ResponsibleTeamIds"         = "teams-managers"
  }
}

resource "octopusdeploy_process_step" "deploy_package" {
  # Package deployment with primary package
  process_id = octopusdeploy_process.example.id
  name       = "Package deployment"
  properties = {
    "Octopus.Action.TargetRoles" = "role-one"
  }
  type = "Octopus.TentaclePackage"
  primary_package = {
    package_id = "my.package"
    feed_id    = data.octopusdeploy_feeds.built_in.feeds[0].id
  }

  execution_properties = {
    "Octopus.Action.RunOnServer" = "True"
  }
}

resource "octopusdeploy_process_steps_order" "example" {
  process_id = octopusdeploy_process.example.id
  steps = [
    octopusdeploy_process_step.run_script.id,
    octopusdeploy_process_step.approval.id,
    octopusdeploy_process_step.deploy_package.id,
  ]
}
