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

# A deployment target trigger belongs to a project, so the data source has to
# name one. This example creates the project and the trigger, then reads them
# back.
data "octopusdeploy_lifecycles" "default" {
  partial_name = "Default Lifecycle"
  skip         = 0
  take         = 1
}

resource "octopusdeploy_project_group" "example" {
  name = "Deployment target trigger example group"
}

resource "octopusdeploy_project" "example" {
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  name             = "Deployment target trigger example project"
  project_group_id = octopusdeploy_project_group.example.id
}

resource "octopusdeploy_environment" "example" {
  name = "Deployment target trigger example environment"
}

# The trigger reacts to events about deployment targets. The filter collections
# decide which targets it reacts to; leaving one out widens the match.
resource "octopusdeploy_project_deployment_target_trigger" "example" {
  name            = "Deployment target trigger example"
  project_id      = octopusdeploy_project.example.id
  should_redeploy = true

  event_groups     = ["Machine"]
  event_categories = ["MachineAdded"]
  roles            = ["web"]
  environment_ids  = [octopusdeploy_environment.example.id]
}

# With no filter beyond the project, this returns every deployment target
# trigger the project holds, in name order. Narrow it with `name` (exact),
# `partial_name`, `ids`, `skip` and `take`.
data "octopusdeploy_project_deployment_target_triggers" "example" {
  project_id = octopusdeploy_project.example.id

  # The data source depends on the project alone, so without this it can be
  # read before the trigger exists and answer with nothing.
  depends_on = [octopusdeploy_project_deployment_target_trigger.example]
}

output "deployment_target_triggers" {
  value = [
    for trigger in data.octopusdeploy_project_deployment_target_triggers.example.project_deployment_target_triggers : {
      id               = trigger.id
      name             = trigger.name
      event_groups     = trigger.event_groups
      event_categories = trigger.event_categories
      roles            = trigger.roles
      environment_ids  = trigger.environment_ids
      should_redeploy  = trigger.should_redeploy
      is_disabled      = trigger.is_disabled
    }
  ]
}
