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

# The fixtures the data sources below read. A Service Fabric deployment target
# needs an environment to exist first.
resource "octopusdeploy_environment" "service_fabric_example" {
  name        = "Service Fabric source environment (OK to delete)"
  description = "Environment used by the Azure Service Fabric cluster deployment target data source example"
}

resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "secure" {
  certificate_store_location        = "LocalMachine"
  certificate_store_name            = "My"
  client_certificate_variable       = "Service Fabric client certificate"
  connection_endpoint               = "tcp://examplecluster.eastus.cloudapp.azure.com:19000"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  name                              = "Service Fabric data source secure target (OK to delete)"
  roles                             = ["service-fabric-data-source"]
  security_mode                     = "SecureClientCertificate"
  server_certificate_thumbprint     = "9f2b0c1d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b"
  tenanted_deployment_participation = "Untenanted"
}

resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "unsecure" {
  connection_endpoint               = "tcp://onpremcluster.example.local:19000"
  environments                      = [octopusdeploy_environment.service_fabric_example.id]
  name                              = "Service Fabric data source unsecure target (OK to delete)"
  roles                             = ["service-fabric-data-source"]
  security_mode                     = "Unsecure"
  tenanted_deployment_participation = "Untenanted"
}

# A data source whose filters are all literal is read while the plan is made,
# before the targets have been created, and so finds nothing. Naming the targets
# in depends_on defers the read until after they exist.
data "octopusdeploy_azure_service_fabric_cluster_deployment_targets" "example" {
  depends_on = [
    octopusdeploy_azure_service_fabric_cluster_deployment_target.secure,
    octopusdeploy_azure_service_fabric_cluster_deployment_target.unsecure,
  ]
  ids          = [octopusdeploy_azure_service_fabric_cluster_deployment_target.secure.id, octopusdeploy_azure_service_fabric_cluster_deployment_target.unsecure.id]
  partial_name = "Service Fabric data source"
  skip         = 0
  take         = 100
}

# The targets that can deploy to the environment and hold the role. Keep role
# names free of spaces here: the provider sends list filters unescaped, and Octopus
# answers a query containing a space with a malformed-request 400 and no targets.
data "octopusdeploy_azure_service_fabric_cluster_deployment_targets" "by_environment_and_role" {
  depends_on = [
    octopusdeploy_azure_service_fabric_cluster_deployment_target.secure,
    octopusdeploy_azure_service_fabric_cluster_deployment_target.unsecure,
  ]
  environments = [octopusdeploy_environment.service_fabric_example.id]
  roles        = ["service-fabric-data-source"]
}

# Octopus health-checks a target as soon as it is added, so a target created
# moments ago is usually Unknown or Unhealthy rather than Healthy. Filter on the
# statuses the targets are actually in when the data source is read.
data "octopusdeploy_azure_service_fabric_cluster_deployment_targets" "by_health" {
  depends_on = [
    octopusdeploy_azure_service_fabric_cluster_deployment_target.secure,
    octopusdeploy_azure_service_fabric_cluster_deployment_target.unsecure,
  ]
  health_statuses = ["Unknown", "Unhealthy", "Unavailable"]
  partial_name    = "Service Fabric data source"
}

output "service_fabric_cluster_targets" {
  value = [
    for target in data.octopusdeploy_azure_service_fabric_cluster_deployment_targets.example.azure_service_fabric_cluster_deployment_targets : {
      name          = target.name
      id            = target.id
      security_mode = target.security_mode
      environments  = target.environments
      roles         = target.roles
    }
  ]
}
