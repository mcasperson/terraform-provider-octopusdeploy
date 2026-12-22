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

# every gateway registered in the space the provider is configured with
data "octopusdeploy_argocd_gateways" "all" {}

# the gateway with exactly this name; Octopus compares gateway names the way it
# compares every other name, so the case of the filter does not matter
data "octopusdeploy_argocd_gateways" "production" {
  name = "Production Argo CD"
}

# every gateway whose name contains "Argo CD"
data "octopusdeploy_argocd_gateways" "argocd" {
  partial_name = "Argo CD"
}

# specific gateways by ID
data "octopusdeploy_argocd_gateways" "by_id" {
  ids = ["ArgoCDGateways-1", "ArgoCDGateways-2"]
}

# the gateways scoped to one environment
data "octopusdeploy_argocd_gateways" "production_environment" {
  environment_ids = [octopusdeploy_environment.production.id]
}

# the gateways Octopus currently considers healthy, which is what tells an
# installation that has stopped connecting apart from one that was never installed
data "octopusdeploy_argocd_gateways" "healthy" {
  health_statuses = ["Healthy"]
}

# gateways in a space other than the one the provider is configured with
data "octopusdeploy_argocd_gateways" "other_space" {
  space_id = "Spaces-2"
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
