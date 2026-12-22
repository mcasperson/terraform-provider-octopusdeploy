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

# The step template the example reads back. A step template is defined once and
# used by many projects, so this is how a configuration finds the one it wants.
resource "octopusdeploy_step_template" "example" {
  action_type     = "Octopus.Script"
  name            = "Example step template"
  description     = "Greets whoever the parameter names"
  step_package_id = "Octopus.Script"
  packages        = []

  parameters = [
    {
      name             = "Example.Message"
      id               = "5b1f0d0e-8f0a-4d34-9d6b-6f2b0f0e5c11"
      label            = "Message"
      help_text        = "The message to print"
      default_value    = "world"
      display_settings = { "Octopus.ControlType" = "SingleLineText" }
    },
  ]

  properties = {
    "Octopus.Action.Script.ScriptBody"   = "echo \"Hello #{Example.Message}\""
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "Bash"
  }
}

# The read takes either `id` or `name`. Naming the template the configuration
# just created is what makes this self-contained.
data "octopusdeploy_step_template" "example" {
  name = octopusdeploy_step_template.example.name

  # The read has to wait for the template, or it can run before it exists.
  depends_on = [octopusdeploy_step_template.example]
}

output "step_template" {
  value = {
    id          = data.octopusdeploy_step_template.example.step_template.id
    name        = data.octopusdeploy_step_template.example.step_template.name
    action_type = data.octopusdeploy_step_template.example.step_template.action_type
    version     = data.octopusdeploy_step_template.example.step_template.version
    space_id    = data.octopusdeploy_step_template.example.step_template.space_id
    parameters  = data.octopusdeploy_step_template.example.step_template.parameters
    properties  = data.octopusdeploy_step_template.example.step_template.properties
  }
}
