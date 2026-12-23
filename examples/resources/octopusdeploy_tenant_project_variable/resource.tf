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
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_project_group" "example" {
  name = "Example project group"
}

# The template is the variable that every tenant receives its own value for.
resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example project"
  project_group_id = octopusdeploy_project_group.example.id

  template {
    name  = "api_endpoint"
    label = "API endpoint"
  }
}

resource "octopusdeploy_tenant" "example" {
  name = "ACME Corporation"
}

# A tenant can only hold a value for a project's variable once it is connected to that project
# and to the environment the value applies to.
resource "octopusdeploy_tenant_project" "example" {
  environment_ids = [octopusdeploy_environment.example.id]
  project_id      = octopusdeploy_project.example.id
  tenant_id       = octopusdeploy_tenant.example.id
}

resource "octopusdeploy_tenant_project_variable" "example" {
  environment_id = octopusdeploy_environment.example.id
  project_id     = octopusdeploy_project.example.id
  template_id    = octopusdeploy_project.example.template[0].id
  tenant_id      = octopusdeploy_tenant.example.id
  value          = "https://acme.example.com/api"

  depends_on = [octopusdeploy_tenant_project.example]
}
