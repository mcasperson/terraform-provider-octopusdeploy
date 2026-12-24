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

# A tag set and a tag for the data source to find.
resource "octopusdeploy_tag_set" "example" {
  name        = "Example tag set"
  description = "Tag set read back by the data source example."
  scopes      = ["Project"]
  type        = "SingleSelect"
}

resource "octopusdeploy_tag" "example" {
  name        = "Example tag"
  tag_set_id  = octopusdeploy_tag_set.example.id
  color       = "#333333"
  description = "Tag read back by the data source example."
}

# An empty `partial_name` matches every tag set in the space, so this filter
# narrows the read to the tag set created above. Use `ids` or `scopes`
# ("Tenant", "Environment", "Project", "Runbook", "Target") to narrow it
# further. `depends_on` makes the read wait for the tag, which the tag set
# alone would not guarantee.
data "octopusdeploy_tag_sets" "example" {
  partial_name = octopusdeploy_tag_set.example.name
  skip         = 0
  take         = 10

  depends_on = [octopusdeploy_tag.example]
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
