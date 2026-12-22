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

# A deployment target tag registers a tag in the space so that deployment
# targets can carry it. A tag carries nothing but its own value, so this is used
# to standardise on a set of tags ahead of the infrastructure that uses them.
# Octopus compares tags case-insensitively, and refuses a tag containing a
# forward slash because it cannot address such a tag afterwards.
resource "octopusdeploy_deployment_target_tag" "canary" {
  tag = "canary"
}

resource "octopusdeploy_deployment_target_tag" "eu_west" {
  tag = "eu-west"
}

# Changing a tag replaces it, because Octopus has no modify endpoint for tags.
# Octopus also refuses to delete a tag that deployment targets still carry.
resource "octopusdeploy_deployment_target_tag" "blue_green" {
  tag = "blue-green"
}

# Read the tags created above by their IDs. The dependency ensures the data
# source runs after the tag resources rather than during the initial plan.
data "octopusdeploy_deployment_target_tags" "selected_tags" {
  ids = [
    octopusdeploy_deployment_target_tag.canary.id,
    octopusdeploy_deployment_target_tag.eu_west.id,
    octopusdeploy_deployment_target_tag.blue_green.id,
  ]
  depends_on = [
    octopusdeploy_deployment_target_tag.canary,
    octopusdeploy_deployment_target_tag.eu_west,
    octopusdeploy_deployment_target_tag.blue_green,
  ]
}

output "selected_tags" {
  value = [for tag in data.octopusdeploy_deployment_target_tags.selected_tags.deployment_target_tags : tag.tag]
}
