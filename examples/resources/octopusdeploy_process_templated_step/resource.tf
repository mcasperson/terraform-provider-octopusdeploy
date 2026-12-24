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
  action_type = "Octopus.Script"
  name        = "Example templated step template"
  description = "Template maintained by Terraform"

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
    {
      name  = "Parameter.Secret"
      id    = "10001000-0000-0000-0000-100010001003"
      label = "Secret Parameter"
      display_settings = {
        "Octopus.ControlType" : "Sensitive"
      }
    },
  ]

  properties = {
    "Octopus.Action.Script.ScriptBody" : "echo '1.#{Parameter.One} ... 2.#{Parameter.Two} ...'"
    "Octopus.Action.Script.ScriptSource" : "Inline"
    "Octopus.Action.Script.Syntax" : "Bash"
  }
}

variable "example_secret" {
  type      = string
  sensitive = true
  default   = "example-secret"
}

resource "octopusdeploy_project_group" "example" {
  name = "Example templated step group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.example.id
  name             = "Example templated step project"
}

resource "octopusdeploy_process" "example" {
  project_id = octopusdeploy_project.example.id
}

# Templated script step
resource "octopusdeploy_process_templated_step" "script" {
  process_id       = octopusdeploy_process.example.id
  name             = "Templated Step"
  template_id      = octopusdeploy_step_template.my_script.id
  template_version = octopusdeploy_step_template.my_script.version

  properties = {
    "Octopus.Action.TargetRoles" = "role-one"
  }

  # Parameter's default value is used when not provided in configuration.
  # Octopus encrypts the value of a parameter with the control type Sensitive.
  parameters = {
    "Parameter.Two"    = "my-example-value"
    "Parameter.Secret" = var.example_secret
  }

  execution_properties = {
    "Octopus.Action.RunOnServer" = "True"
    "My.Custom.Property"         = "Something"
  }
}
