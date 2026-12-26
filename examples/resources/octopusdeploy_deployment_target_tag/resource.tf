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

# This tag has no effect. Octopus keeps it in a separate list that deployment
# targets, steps and the Octopus portal do not use.
resource "octopusdeploy_deployment_target_tag" "canary" {
  tag = "canary"
}

# To define a tag that deployment targets can use, add it to the tag set
# "Default Target Tags", which every space has. Octopus refuses to delete such a
# tag while a deployment target uses it.
data "octopusdeploy_tag_sets" "target_tags" {
  partial_name = "Default Target Tags"
}

resource "octopusdeploy_tag" "eu_west" {
  name       = "eu-west"
  color      = "#6e6e6e"
  tag_set_id = one([for tag_set in data.octopusdeploy_tag_sets.target_tags.tag_sets : tag_set.id if tag_set.name == "Default Target Tags"])
}

resource "octopusdeploy_environment" "example" {
  name = "Example environment"
}

resource "octopusdeploy_cloud_region_deployment_target" "example" {
  name         = "Example target"
  environments = [octopusdeploy_environment.example.id]
  roles        = [octopusdeploy_tag.eu_west.name]
}
