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

# The project template must already be published in Platform Hub and shared with
# this space. This one has the slug "web-service" and defines the parameters
# Site.Name (text), Api.Key (sensitive) and App.Package (package).
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  take         = 1
}

data "octopusdeploy_feeds" "built_in" {
  feed_type = "BuiltIn"
  take      = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Example templated projects"
}

variable "api_key" {
  type      = string
  sensitive = true
  default   = "replace-me"
}

resource "octopusdeploy_project" "example" {
  name             = "Example templated project"
  project_group_id = octopusdeploy_project_group.example.id

  # Leave this out when the template manages the channels and lifecycles.
  lifecycle_id = data.octopusdeploy_lifecycles.default.lifecycles[0].id

  project_template = {
    slug         = "web-service"
    version_mask = "1.X"

    # Parameters that are not named here can be managed in Octopus.
    parameter_values = {
      "Site.Name" = "Checkout"
    }

    sensitive_parameter_values = {
      "Api.Key" = var.api_key
    }

    package_parameter_values = {
      "App.Package" = {
        package_id = "Acme.Checkout"
        feed_id    = data.octopusdeploy_feeds.built_in.feeds[0].id
      }
    }
  }
}
