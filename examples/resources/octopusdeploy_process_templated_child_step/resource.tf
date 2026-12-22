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

# Template
resource "octopusdeploy_step_template" "my_script" {
  action_type     = "Octopus.Script"
  name            = "Example templated child step template"
  description     = "Template maintained by Terraform"
  step_package_id = "Octopus.Script"

  # Package-less steps leave this empty; when a package is declared its
  # feed_id must name an existing feed.
  packages = []

  parameters = [
    {
      name          = "Parameter.One"
      id            = "10001000-0000-0000-0000-100010001001"
      label         = "First Parameter"
      default_value = "default-value-one"
      display_settings = {
        "Octopus.ControlType" : "SingleLineText"
      }
    },
    {
      name  = "Parameter.Two"
      id    = "10001000-0000-0000-0000-100010001002"
      label = "Second Parameter"
      display_settings = {
        "Octopus.ControlType" : "SingleLineText"
      }
    },
  ]

  properties = {
    "Octopus.Action.Script.ScriptBody"   : "echo '1.#{Parameter.One} ... 2.#{Parameter.Two} ...'"
    "Octopus.Action.Script.ScriptSource" : "Inline"
    "Octopus.Action.Script.Syntax"       : "Bash"
  }
}

resource "octopusdeploy_project_group" "example" {
  name = "Example templated child group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.example.id
  name             = "Example templated child project"
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

resource "octopusdeploy_process_step" "parent" {
  process_id = octopusdeploy_process.example.id
  name       = "Parent Step"
  properties = {
    "Octopus.Action.MaxParallelism" = "2"
    "Octopus.Action.TargetRoles"    = "role-one"
  }
  type = "Octopus.Script"
  execution_properties = {
    "Octopus.Action.RunOnServer"         = "True"
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = <<-EOT
      Write-Host "Parent Step"
    EOT
  }
}

# Templated script child step
resource "octopusdeploy_process_templated_child_step" "script" {
  process_id       = octopusdeploy_process.example.id
  parent_id        = octopusdeploy_process_step.parent.id
  name             = "Templated Child Step"
  template_id      = octopusdeploy_step_template.my_script.id
  template_version = octopusdeploy_step_template.my_script.version

  # Parameter's default value is used when not provided in configuration
  parameters = {
    "Parameter.Two" = "my-second-value"
  }

  execution_properties = {
    "Octopus.Action.RunOnServer" = "True"
    "My.Custom.Property"         = "Something"
  }
}
