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

# The freeze sets the time. It blocks nothing until a scope, such as the one at the
# end, adds something to it. The end must be in the future.
resource "octopusdeploy_deployment_freeze" "summer_break" {
  name  = "Summer break (OK to Delete)"
  start = "2030-06-25T00:00:00+10:00"
  end   = "2030-06-27T00:00:00+10:00"
}

data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "retail" {
  name = "Retail"
}

resource "octopusdeploy_environment" "emea" {
  name = "EMEA (OK to Delete)"
}

# A tenant scope does not block deployments without a tenant. This project does not
# allow them.
resource "octopusdeploy_project" "point_of_sale" {
  lifecycle_id                      = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name                              = "Point of sale (OK to Delete)"
  project_group_id                  = octopusdeploy_project_group.retail.id
  tenanted_deployment_participation = "Tenanted"
}

resource "octopusdeploy_tenant" "northwind" {
  name = "Northwind (OK to Delete)"
}

resource "octopusdeploy_tenant_project" "northwind_point_of_sale" {
  tenant_id       = octopusdeploy_tenant.northwind.id
  project_id      = octopusdeploy_project.point_of_sale.id
  environment_ids = [octopusdeploy_environment.emea.id]
}

# Blocks deployments of the project to this environment for this tenant. Octopus only
# accepts a tenant that is connected to the project in the environment. The tenant ID
# therefore comes from the octopusdeploy_tenant_project, so that Terraform connects
# the tenant first, and removes the scope before it disconnects the tenant.
resource "octopusdeploy_deployment_freeze_tenant" "northwind_emea_freeze" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.summer_break.id
  tenant_id           = octopusdeploy_tenant_project.northwind_point_of_sale.tenant_id
  project_id          = octopusdeploy_project.point_of_sale.id
  environment_id      = octopusdeploy_environment.emea.id
}
