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

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Example project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_tenant" "example" {
  name = "ACME Corporation"
}

# Connects the tenant to the project for the listed environments. The order of
# environment_ids is not significant.
resource "octopusdeploy_tenant_project" "example" {
  environment_ids = [octopusdeploy_environment.example.id]
  project_id      = octopusdeploy_project.example.id
  tenant_id       = octopusdeploy_tenant.example.id
}
