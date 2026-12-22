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

data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example Git trigger group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example Git trigger project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_channel" "example" {
  name       = "Example Git trigger channel"
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

# A Git trigger watches a Git dependency of a deployment action, so the project
# needs a deployment process whose step declares one. The step also needs a
# target role, which every action requires.
resource "octopusdeploy_process_step" "example" {
  process_id = octopusdeploy_process.example.id
  name       = "Deploy web app"
  slug       = "deploy-web-app"
  type       = "Octopus.Script"

  git_dependencies = {
    shared_config = {
      repository_uri       = "https://github.com/octopus/demo.git"
      default_branch       = "main"
      git_credential_type  = "Anonymous"
      github_connection_id = ""
    }
  }

  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host hello"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
  }
}

# `sources` names the step by its slug and the watched dependency by its name.
# The include and exclude path filters are both required, and may be empty.
resource "octopusdeploy_git_trigger" "example" {
  name        = "Example Git trigger"
  description = "Creates a release when shared_config changes"
  space_id    = octopusdeploy_project.example.space_id
  project_id  = octopusdeploy_project.example.id
  channel_id  = octopusdeploy_channel.example.id

  sources = [
    {
      deployment_action_slug = octopusdeploy_process_step.example.slug
      git_dependency_name    = "shared_config"
      include_file_paths     = ["src", "config"]
      exclude_file_paths     = ["docs"]
    },
  ]

  depends_on = [
    octopusdeploy_process_step.example,
  ]
}
