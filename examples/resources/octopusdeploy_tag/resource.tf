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

# A tag always belongs to a tag set.
resource "octopusdeploy_tag_set" "example" {
  description = "Provides tenants with access to certain early access programs."
  name        = "Early Access Program (EAP)"
  scopes      = ["Tenant"]
  type        = "MultiSelect"
}

resource "octopusdeploy_tag" "example" {
  color       = "#6e6e6e"
  description = "Tenants taking part in the beta programme."
  name        = "Beta"
  sort_order  = 1
  tag_set_id  = octopusdeploy_tag_set.example.id
}
