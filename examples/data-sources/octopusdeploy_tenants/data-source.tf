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

# An empty `partial_name` matches every tenant, so this lists what the space
# holds, paged with `skip` and `take`. Narrow the result with `name`,
# `partial_name`, `ids`, `tags`, `project_id`, `is_disabled` or `is_clone`.
data "octopusdeploy_tenants" "example" {
  partial_name = ""
  skip         = 0
  take         = 10
}

output "tenants" {
  value = [
    for tenant in data.octopusdeploy_tenants.example.tenants : {
      id          = tenant.id
      name        = tenant.name
      is_disabled = tenant.is_disabled
      tenant_tags = tenant.tenant_tags
    }
  ]
}
