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

resource "octopusdeploy_deployment_target_tag" "canary" {
  tag = "data-canary"
}

resource "octopusdeploy_deployment_target_tag" "eu_west" {
  tag = "data-eu-west"
}

resource "octopusdeploy_deployment_target_tag" "blue_green" {
  tag = "data-blue-green"
}

# Every tag registered in the space, after the fixtures above have been created.
data "octopusdeploy_deployment_target_tags" "all" {
  depends_on = [
    octopusdeploy_deployment_target_tag.canary,
    octopusdeploy_deployment_target_tag.eu_west,
    octopusdeploy_deployment_target_tag.blue_green,
  ]
}

# The tag with exactly this name; Octopus compares tags case-insensitively.
data "octopusdeploy_deployment_target_tags" "canary" {
  name       = "DATA-CANARY"
  depends_on = [octopusdeploy_deployment_target_tag.canary]
}

# Every tag whose name contains "data-eu".
data "octopusdeploy_deployment_target_tags" "regional" {
  partial_name = "data-eu"
  depends_on   = [octopusdeploy_deployment_target_tag.eu_west]
}

# Specific tags by ID, which for this resource is the tag itself.
data "octopusdeploy_deployment_target_tags" "by_id" {
  ids = [
    octopusdeploy_deployment_target_tag.canary.id,
    octopusdeploy_deployment_target_tag.eu_west.id,
  ]
  depends_on = [
    octopusdeploy_deployment_target_tag.canary,
    octopusdeploy_deployment_target_tag.eu_west,
  ]
}

output "tag_names" {
  value = [for tag in data.octopusdeploy_deployment_target_tags.regional.deployment_target_tags : tag.tag]
}
