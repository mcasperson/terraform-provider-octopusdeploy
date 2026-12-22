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

# A tenant project is a tenant subscribed to a project, so the example creates
# the tenanted project, the tenant and the subscription, then reads them back.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Tenant project example group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Tenant project example project"
  project_group_id = octopusdeploy_project_group.example.id

  # A tenant can only subscribe to a project that takes tenants.
  tenanted_deployment_participation = "Tenanted"
}

resource "octopusdeploy_environment" "example" {
  name = "Tenant project example environment"
}

resource "octopusdeploy_tenant" "example" {
  name = "Tenant project example tenant"
}

resource "octopusdeploy_tenant_project" "example" {
  tenant_id       = octopusdeploy_tenant.example.id
  project_id      = octopusdeploy_project.example.id
  environment_ids = [octopusdeploy_environment.example.id]
}

# The read needs at least one tenant or one project to search on - a bare read
# has nothing to ask Octopus for. `environment_ids` then keeps only the
# subscriptions that include one of those environments.
data "octopusdeploy_tenant_projects" "example" {
  tenant_ids      = [octopusdeploy_tenant.example.id]
  project_ids     = [octopusdeploy_project.example.id]
  environment_ids = [octopusdeploy_environment.example.id]

  # The read has to wait for the subscription, or it answers before it exists.
  depends_on = [octopusdeploy_tenant_project.example]
}

# One entry per tenant and project pair that matches, reporting the environments
# the tenant is subscribed to in that project.
output "tenant_projects" {
  value = [
    for subscription in data.octopusdeploy_tenant_projects.example.tenant_projects : {
      id              = subscription.id
      tenant_id       = subscription.tenant_id
      project_id      = subscription.project_id
      environment_ids = subscription.environment_ids
    }
  ]
}
