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

# The tags an environment carries. Octopus stores an environment tag by the
# canonical name of the tag - the name of its tag set and the name of the tag
# joined with a slash - and refuses a name that does not match a tag it holds, so
# the tag set and the tag are declared here and their names composed below.
resource "octopusdeploy_tag_set" "data_residency" {
  name   = "Data residency (OK to Delete)"
  scopes = ["Environment"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "apac" {
  color      = "#000000"
  name       = "APAC"
  tag_set_id = octopusdeploy_tag_set.data_residency.id
}

resource "octopusdeploy_environment" "example" {
  allow_dynamic_infrastructure = false
  description                  = "An environment for the development team."
  name                         = "Development Environment (OK to Delete)"
  use_guided_failure           = false

  environment_tags = ["${octopusdeploy_tag_set.data_residency.name}/${octopusdeploy_tag.apac.name}"]

  jira_extension_settings {
    environment_type = "unmapped"
  }

  jira_service_management_extension_settings {
    is_enabled = false
  }

  servicenow_extension_settings {
    is_enabled = false
  }
}
