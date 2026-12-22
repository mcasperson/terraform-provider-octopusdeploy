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

# every tag registered in the space
data "octopusdeploy_deployment_target_tags" "all" {}

# the tag with exactly this name; Octopus compares tags case-insensitively
data "octopusdeploy_deployment_target_tags" "canary" {
  name = "canary"
}

# every tag whose name contains "eu"
data "octopusdeploy_deployment_target_tags" "regional" {
  partial_name = "eu"
}

# specific tags by ID, which for this resource is the tag itself
data "octopusdeploy_deployment_target_tags" "by_id" {
  ids = ["canary", "eu-west"]
}

# the tags one deployment target carries
data "octopusdeploy_deployment_target_tags" "web_server" {
  machine_ids = ["Machines-123"]
}

# tags in a space other than the one the provider is configured with
data "octopusdeploy_deployment_target_tags" "other_space" {
  space_id = "Spaces-2"
}

output "tag_names" {
  value = [for tag in data.octopusdeploy_deployment_target_tags.regional.deployment_target_tags : tag.tag]
}
