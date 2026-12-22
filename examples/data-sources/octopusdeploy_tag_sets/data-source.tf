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

# An empty `partial_name` matches every tag set, so this lists what the space
# holds, paged with `skip` and `take`. Narrow it with `partial_name`, `ids` or
# `scopes` ("Tenant", "Environment", "Project", "Runbook", "Target").
data "octopusdeploy_tag_sets" "example" {
  partial_name = ""
  skip         = 0
  take         = 10
}

output "tag_sets" {
  value = [
    for tag_set in data.octopusdeploy_tag_sets.example.tag_sets : {
      id     = tag_set.id
      name   = tag_set.name
      type   = tag_set.type
      scopes = tag_set.scopes
      tags   = [for tag in tag_set.tags : tag.canonical_tag_name]
    }
  ]
}
