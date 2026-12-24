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

# The fixtures below give the data sources something to find: a freeze scoped to
# one project and one tenant. Each data source names the scope resources in
# depends_on as well as the freeze, so it is read after those scopes are written.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "retail" {
  name = "Freeze lookup (OK to Delete)"
}

resource "octopusdeploy_environment" "emea" {
  name = "Freeze lookup EMEA (OK to Delete)"
}

resource "octopusdeploy_project" "point_of_sale" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Freeze lookup project (OK to Delete)"
  project_group_id = octopusdeploy_project_group.retail.id
}

resource "octopusdeploy_tenant" "northwind" {
  name = "Freeze lookup tenant (OK to Delete)"
}

# The tenant must be connected to the project in the environment before a tenant
# scope can name the three of them together.
resource "octopusdeploy_tenant_project" "northwind_point_of_sale" {
  tenant_id       = octopusdeploy_tenant.northwind.id
  project_id      = octopusdeploy_project.point_of_sale.id
  environment_ids = [octopusdeploy_environment.emea.id]
}

resource "octopusdeploy_deployment_freeze" "summer_break" {
  name  = "Summer break (OK to Delete)"
  start = "2030-06-25T00:00:00+10:00"
  end   = "2030-06-27T00:00:00+10:00"
}

resource "octopusdeploy_deployment_freeze_project" "point_of_sale_scope" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.summer_break.id
  project_id          = octopusdeploy_project.point_of_sale.id
  environment_ids     = [octopusdeploy_environment.emea.id]
}

# Octopus refuses the tenant scope until the tenant is connected to the project,
# and the two resources share no attribute Terraform could order them by, so the
# connection is named explicitly.
resource "octopusdeploy_deployment_freeze_tenant" "northwind_scope" {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.summer_break.id
  tenant_id           = octopusdeploy_tenant.northwind.id
  project_id          = octopusdeploy_project.point_of_sale.id
  environment_id      = octopusdeploy_environment.emea.id

  depends_on = [octopusdeploy_tenant_project.northwind_point_of_sale]
}

# partial_name matches part of the freeze name.
data "octopusdeploy_deployment_freezes" "by_name" {
  partial_name = "Summer break"
  skip         = 0
  take         = 10

  depends_on = [
    octopusdeploy_deployment_freeze_project.point_of_sale_scope,
    octopusdeploy_deployment_freeze_tenant.northwind_scope,
  ]
}

# project_ids returns the freezes whose project scope names one of the projects.
data "octopusdeploy_deployment_freezes" "by_project" {
  project_ids = [octopusdeploy_project.point_of_sale.id]
  skip        = 0
  take        = 10

  depends_on = [
    octopusdeploy_deployment_freeze_project.point_of_sale_scope,
    octopusdeploy_deployment_freeze_tenant.northwind_scope,
  ]
}

# tenant_ids returns the freezes whose tenant scope names one of the tenants.
data "octopusdeploy_deployment_freezes" "by_tenant" {
  tenant_ids = [octopusdeploy_tenant.northwind.id]
  skip       = 0
  take       = 10

  depends_on = [
    octopusdeploy_deployment_freeze_project.point_of_sale_scope,
    octopusdeploy_deployment_freeze_tenant.northwind_scope,
  ]
}

output "freezes_by_name" {
  value = [for freeze in data.octopusdeploy_deployment_freezes.by_name.deployment_freezes : freeze.name]
}

output "freezes_by_project" {
  value = [for freeze in data.octopusdeploy_deployment_freezes.by_project.deployment_freezes : freeze.name]
}

output "freezes_by_tenant" {
  value = [for freeze in data.octopusdeploy_deployment_freezes.by_tenant.deployment_freezes : freeze.name]
}
