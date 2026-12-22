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

resource "octopusdeploy_environment" "service_fabric_example" {
  name        = "Service Fabric target environment (OK to delete)"
  description = "Environment used by the Azure Service Fabric cluster deployment target example"
}

resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "example" {
  connection_endpoint               = "https://examplecluster.eastus2.azurefd.net:19000"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  name                              = "Azure Service Fabric Cluster Deployment Target (OK to Delete)"
  roles                             = ["Development Team", "System Administrators"]
  tenanted_deployment_participation = "Untenanted"
}
