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

data "octopusdeploy_aws_ecs_cluster_deployment_targets" "example" {
  environments = ["Environments-123", "Environments-321"]
  ids          = ["Machines-123"]
  name         = "Amazon ECS Cluster Deployment Target"
  partial_name = "Amazon ECS"
  skip         = 5
  take         = 100
}
