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

resource "octopusdeploy_tenant_project_variable" "example" {
  environment_id = "environment-123"
  project_id = "project-123"
  template_id = "template-123"
  tenant_id = "tenant-123"
  value = "my-tenant-project-variable-value"
}