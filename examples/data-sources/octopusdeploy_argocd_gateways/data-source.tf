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

# The gateway the data sources below look for. Registering it is what makes it
# visible to Octopus, and the client_id is the identity the gateway installation
# presents when it connects.
resource "octopusdeploy_environment" "production" {
  name = "Argo CD production (OK to Delete)"
}

resource "octopusdeploy_argocd_gateway" "production" {
  name            = "Production Argo CD (OK to Delete)"
  client_id       = "8f7d2be1-3b0f-4a02-9c1c-0f6d8f4b6d11"
  environment_ids = [octopusdeploy_environment.production.id]
  web_ui_uri      = "https://argocd.example.com"
}

# A data source whose filters are all literal is read while the plan is made,
# before the gateway has been registered, and so finds nothing. Naming the gateway
# in depends_on defers the read until after it exists.
data "octopusdeploy_argocd_gateways" "all" {
  depends_on = [octopusdeploy_argocd_gateway.production]
}

# the gateway with exactly this name; Octopus compares gateway names the way it
# compares every other name, so the case of the filter does not matter
data "octopusdeploy_argocd_gateways" "production" {
  name = octopusdeploy_argocd_gateway.production.name
}

# every gateway whose name contains "Argo CD"
data "octopusdeploy_argocd_gateways" "argocd" {
  partial_name = "Argo CD"
  depends_on   = [octopusdeploy_argocd_gateway.production]
}

# specific gateways by ID
data "octopusdeploy_argocd_gateways" "by_id" {
  ids = [octopusdeploy_argocd_gateway.production.id]
}

# the gateways scoped to one environment. The environment exists before the gateway
# does, so the gateway is named in depends_on as well.
data "octopusdeploy_argocd_gateways" "production_environment" {
  environment_ids = [octopusdeploy_environment.production.id]
  depends_on      = [octopusdeploy_argocd_gateway.production]
}

# the gateways Octopus currently considers healthy, which is what tells an
# installation that has stopped connecting apart from one that was never installed.
# A gateway nobody has installed is not Healthy, so this answers an empty list.
data "octopusdeploy_argocd_gateways" "healthy" {
  health_statuses = ["Healthy"]
  depends_on      = [octopusdeploy_argocd_gateway.production]
}

# A second space, which holds no gateways, so its data source answers an empty list.
resource "octopusdeploy_space" "reporting" {
  name                  = "Argo CD reporting (OK to Delete)"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}

# gateways in a space other than the one the provider is configured with
data "octopusdeploy_argocd_gateways" "other_space" {
  space_id = octopusdeploy_space.reporting.id
}

output "gateway_versions" {
  value = [
    for gateway in data.octopusdeploy_argocd_gateways.all.argocd_gateways : {
      name            = gateway.name
      client_id       = gateway.client_id
      gateway_version = try(gateway.install_details.gateway_version, "not installed yet")
    }
  ]
}
