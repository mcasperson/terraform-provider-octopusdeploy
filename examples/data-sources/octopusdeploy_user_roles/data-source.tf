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

# A user role for the data source to find. The data source only reads, so without
# this resource the IDs and names below would refer to roles that may not exist.
resource "octopusdeploy_user_role" "example" {
  # Leave can_be_deleted and the *_permission_descriptions attributes out: Octopus
  # sets them itself, and writing them can never converge.
  description                = "Read-only access for the user roles data source example."
  granted_space_permissions  = ["DeploymentView"]
  granted_system_permissions = []
  name                       = "Data source example role"
}

# The role created above, selected by its ID. The ID is known only once the role
# exists, so Terraform reads this data source after the role is created.
data "octopusdeploy_user_roles" "by_id" {
  ids = [octopusdeploy_user_role.example.id]
}

# Roles whose name contains the partial name. A literal filter alone would be read
# while the plan is made, before the role exists, so depends_on delays the read.
data "octopusdeploy_user_roles" "by_name" {
  partial_name = "data source example"
  depends_on   = [octopusdeploy_user_role.example]
}

# skip and take page through the results: skip none and take at most 10 roles.
data "octopusdeploy_user_roles" "paged" {
  partial_name = "data source example"
  skip         = 0
  take         = 10
  depends_on   = [octopusdeploy_user_role.example]
}

output "user_role_names" {
  value = [for role in data.octopusdeploy_user_roles.by_id.user_roles : role.name]
}

output "partial_name_match_count" {
  value = length(data.octopusdeploy_user_roles.by_name.user_roles)
}
