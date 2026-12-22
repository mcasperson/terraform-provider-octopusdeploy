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
  partial_name = ""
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

resource "octopusdeploy_channel" "example" {
  name       = "Example channel"
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

# A Git trigger watches the Git dependencies of a deployment step, so the
# project needs a process holding a step that declares one.
resource "octopusdeploy_process_step" "example" {
  process_id = octopusdeploy_process.example.id
  name       = "Example step"
  slug       = "example-step"
  type       = "Octopus.Script"

  git_dependencies = {
    my_lib = {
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

resource "octopusdeploy_git_trigger" "example" {
  name        = "Example Git trigger"
  description = "Watches the src directory of the my_lib dependency"
  project_id  = octopusdeploy_project.example.id
  channel_id  = octopusdeploy_channel.example.id

  sources = [
    {
      deployment_action_slug = octopusdeploy_process_step.example.slug
      git_dependency_name    = "my_lib"
      include_file_paths     = ["src"]
      exclude_file_paths     = ["docs"]
    },
  ]
}

data "octopusdeploy_git_triggers" "example" {
  project_id = octopusdeploy_project.example.id

  depends_on = [octopusdeploy_git_trigger.example]
}
