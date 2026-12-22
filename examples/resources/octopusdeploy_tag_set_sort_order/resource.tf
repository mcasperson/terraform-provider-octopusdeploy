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

resource "octopusdeploy_tag_set" "region" {
  name = "Region"
}

resource "octopusdeploy_tag_set" "tier" {
  name = "Tier"
}

# Tag sets not listed keep their current relative order after the listed ones.
resource "octopusdeploy_tag_set_sort_order" "default" {
  tag_set_ids = [
    octopusdeploy_tag_set.tier.id,
    octopusdeploy_tag_set.region.id,
  ]
}
