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

# The freeze covers a window of time. Octopus rejects a freeze whose end date has
# already passed, so the window is written in the future.
resource "octopusdeploy_deployment_freeze" "summer_break" {
  name  = "Summer break (OK to Delete)"
  start = "2030-06-25T00:00:00+10:00"
  end   = "2030-06-27T00:00:00+08:00"
}

# A tenant scope names one tenant, project and environment. Octopus only accepts
# the combination when the tenant is connected to the project in that
# environment, so the tenant project subscription is declared here as well.
data "octopusdeploy_lifecycles" "default" {
  partial_name = ""
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "retail" {
  name = "Retail"
}

resource "octopusdeploy_environment" "emea" {
  name = "EMEA (OK to Delete)"
}

resource "octopusdeploy_project" "point_of_sale" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Point of sale (OK to Delete)"
  project_group_id = octopusdeploy_project_group.retail.id
}

resource "octopusdeploy_tenant" "northwind" {
  name = "Northwind (OK to Delete)"
}

resource "octopusdeploy_tenant_project" "northwind_point_of_sale" {
  tenant_id       = octopusdeploy_tenant.northwind.id
  project_id      = octopusdeploy_project.point_of_sale.id
  environment_ids = [octopusdeploy_environment.emea.id]
}

# A tenant scope covers a single tenant in a single environment of a single
# project; the three IDs together are the identity of the scope.
resource "octopusdeploy_deployment_freeze_tenant" "northwind_emea_freeze" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.summer_break.id
  tenant_id           = octopusdeploy_tenant.northwind.id
  project_id          = octopusdeploy_project.point_of_sale.id
  environment_id      = octopusdeploy_environment.emea.id
}
