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

resource "octopusdeploy_aws_account" "example" {
  access_key = "access-key"
  name       = "AWS Account (OK to Delete)"
  secret_key = "###########" # required; get from secure environment/store
}

resource "octopusdeploy_aws_ecs_cluster_deployment_target" "example" {
  account_id                           = octopusdeploy_aws_account.example.id
  assume_role                          = true
  assumed_role_arn                     = "arn:aws:iam::123456789012:role/octopus-ecs-deploy"
  assumed_role_session                 = "octopus"
  cluster_name                         = "my-cluster"
  default_worker_pool_id               = "WorkerPools-123"
  environments                         = ["Environments-123", "Environment-321"]
  name                                 = "Amazon ECS Cluster Deployment Target (OK to Delete)"
  region                               = "us-east-1"
  roles                                = ["Development Team", "System Administrators"]
}

resource "octopusdeploy_aws_ecs_cluster_deployment_target" "instance_role" {
  cluster_name = "my-other-cluster"
  environments = ["Environments-123"]
  name         = "Amazon ECS Cluster Deployment Target Using The Instance Role (OK to Delete)"
  region       = "ap-southeast-2"
  roles        = ["Development Team"]

  # the role attached to the Octopus Server (or the worker pool running the
  # step) is used instead of an account, so no account_id is required
  use_instance_role = true
}
