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

# Every Octopus Deploy instance has a Default lifecycle.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

resource "octopusdeploy_library_variable_set" "example" {
  description = "Settings shared by every project that includes this variable set."
  name        = "Shared application settings"

  template {
    default_value = "support@example.com"
    help_text     = "The address support requests are sent to."
    label         = "Support email"
    name          = "SupportEmail"
  }
}

# A tenant only gets a value for a common variable once it is connected to a
# project that includes the library variable set defining the template.
resource "octopusdeploy_project" "example" {
  included_library_variable_sets = [octopusdeploy_library_variable_set.example.id]
  lifecycle_id                   = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name                           = "Example project"
  project_group_id               = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_tenant" "example" {
  description = "The customer that the EMEA deployments belong to."
  name        = "ACME Corporation"
}

resource "octopusdeploy_tenant_project" "example" {
  environment_ids = [octopusdeploy_environment.example.id]
  project_id      = octopusdeploy_project.example.id
  tenant_id       = octopusdeploy_tenant.example.id
}

resource "octopusdeploy_tenant_common_variable" "example" {
  library_variable_set_id = octopusdeploy_library_variable_set.example.id
  template_id             = octopusdeploy_library_variable_set.example.template_ids["SupportEmail"]
  tenant_id               = octopusdeploy_tenant.example.id
  value                   = "acme-support@example.com"

  depends_on = [octopusdeploy_tenant_project.example]
}
