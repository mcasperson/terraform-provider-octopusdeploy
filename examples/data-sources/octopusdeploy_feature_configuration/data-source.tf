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

# The one feature configuration the instance holds. It is system wide, so a
# space does not narrow it, and Octopus answers with it whether or not anything
# has ever been written to it - the features it reports are the ones the instance
# runs with, however they got there.
data "octopusdeploy_feature_configuration" "current" {}

# What a deployment of this stack has to expect of the instance, so that a
# project can be written for the features it will actually find.
output "instance_features" {
  value = {
    built_in_workers            = data.octopusdeploy_feature_configuration.current.built_in_worker_enabled
    community_action_templates  = data.octopusdeploy_feature_configuration.current.community_action_templates_enabled
    webhook_triggers            = data.octopusdeploy_feature_configuration.current.webhook_trigger_enabled
    github_app                  = data.octopusdeploy_feature_configuration.current.github_app_enabled
    kubernetes_target_discovery = data.octopusdeploy_feature_configuration.current.kubernetes_cloud_target_discovery_enabled
  }
}

# The edition a script step gets when it names none of its own, which is null
# when the instance holds none and lets the machine a step runs on decide.
output "powershell_edition" {
  value = data.octopusdeploy_feature_configuration.current.default_powershell_edition
}
