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

resource "octopusdeploy_environment" "ecs_example" {
  name        = "Amazon ECS target environment (OK to delete)"
  description = "Environment used by the Amazon ECS cluster deployment target examples"
}

resource "octopusdeploy_static_worker_pool" "ecs_example" {
  name        = "Amazon ECS target worker pool (OK to delete)"
  description = "Worker pool that runs steps against the Amazon ECS cluster deployment target"
}

resource "octopusdeploy_aws_account" "ecs_example" {
  access_key = "AKIAIOSFODNN7EXAMPLE"
  name       = "Amazon ECS target AWS account (OK to delete)"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" # read this from a secure environment/store
}

resource "octopusdeploy_aws_ecs_cluster_deployment_target" "example" {
  account_id             = octopusdeploy_aws_account.ecs_example.id
  assume_role            = true
  assumed_role_arn       = "arn:aws:iam::123456789012:role/octopus-ecs-deploy"
  assumed_role_session   = "octopus"
  cluster_name           = "my-cluster"
  default_worker_pool_id = octopusdeploy_static_worker_pool.ecs_example.id
  environments           = [octopusdeploy_environment.ecs_example.id]
  name                   = "Amazon ECS Cluster Deployment Target (OK to Delete)"
  region                 = "us-east-1"
  roles                  = ["Development Team", "System Administrators"]

  tenanted_deployment_participation = "Untenanted"
}

resource "octopusdeploy_aws_ecs_cluster_deployment_target" "instance_role" {
  cluster_name           = "my-other-cluster"
  default_worker_pool_id = octopusdeploy_static_worker_pool.ecs_example.id
  environments           = [octopusdeploy_environment.ecs_example.id]
  name                   = "Amazon ECS Cluster Deployment Target Using The Instance Role (OK to Delete)"
  region                 = "ap-southeast-2"
  roles                  = ["Development Team"]

  # the role attached to the Octopus Server (or the worker pool running the
  # step) is used instead of an account, so no account_id is required
  use_instance_role = true
}
