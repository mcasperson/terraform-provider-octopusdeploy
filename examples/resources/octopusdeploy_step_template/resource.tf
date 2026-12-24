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

# A step template that packages a script names the feed the package comes from;
# the built-in step template library feed is always present on an instance.
data "octopusdeploy_feeds" "built_in" {
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_step_template" "example" {
  action_type = "Octopus.Script"
  name        = "Example"
  description = "Example script step template"
  packages = [
    {
      package_id           = "my.scripts"
      acquisition_location = "Server"
      feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
      name                 = "My Scripts"
      version              = "1.0.0"
      properties = {
        extract        = "True"
        purpose        = ""
        selection_mode = "immediate"
      }
    }
  ]

  parameters = [
    {
      name      = "Text.Plain"
      id        = "10001000-0000-0000-0000-100010001001"
      label     = "Plain text"
      help_text = "Random text value"
      display_settings = {
        "Octopus.ControlType" : "SingleLineText"
      }
      default_value = "initial text"
    },
    {
      name      = "My.Secret"
      id        = "10001000-0000-0000-0000-100010001002"
      label     = "Secret value"
      help_text = "Some secret value"
      display_settings = {
        "Octopus.ControlType" : "Sensitive"
      }
      # A Sensitive control keeps its default out of the plan output; a real
      # deployment supplies it from a secret store rather than in the template.
      default_sensitive_value = "an-example-secret-value"
    },
    {
      name      = "My.Bound.Secret"
      id        = "10001000-0000-0000-0000-100010001003"
      label     = "Secret value from a variable"
      help_text = "Defaults to a sensitive variable of the project"
      display_settings = {
        "Octopus.ControlType" : "Sensitive"
      }
      # A variable reference names a secret without being one, so it belongs in
      # default_value. Octopus keeps it as plain text.
      default_value = "#{DefaultPasswordVariable}"
    },
  ]

  properties = {
    "Octopus.Action.Script.ScriptBody" : "echo '1.#{Text.Plain}'"
    "Octopus.Action.Script.ScriptSource" : "Inline"
    "Octopus.Action.Script.Syntax" : "Bash"
  }
}
