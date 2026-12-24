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

# The fixtures the data sources below read. An Amazon ECS cluster target needs an
# environment, a worker pool and an Amazon Web Services account to exist first.
resource "octopusdeploy_environment" "ecs_example" {
  name        = "Amazon ECS data source environment (OK to delete)"
  description = "Environment used by the Amazon ECS cluster deployment target data source example"
}

resource "octopusdeploy_static_worker_pool" "ecs_example" {
  name        = "Amazon ECS data source worker pool (OK to delete)"
  description = "Worker pool that runs steps against the Amazon ECS cluster deployment target"
}

resource "octopusdeploy_aws_account" "ecs_example" {
  access_key = "AKIAIOSFODNN7EXAMPLE"
  name       = "Amazon ECS data source AWS account (OK to delete)"
  secret_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY" # read this from a secure environment/store
}

resource "octopusdeploy_aws_ecs_cluster_deployment_target" "example" {
  account_id                           = octopusdeploy_aws_account.ecs_example.id
  assume_role                          = true
  assumed_role_arn                     = "arn:aws:iam::123456789012:role/octopus-ecs-deploy"
  assumed_role_session                 = "octopus"
  assume_role_external_id              = "octopus-external-id"
  assume_role_session_duration_seconds = 3600
  cluster_name                         = "my-cluster"
  default_worker_pool_id               = octopusdeploy_static_worker_pool.ecs_example.id
  environments                         = [octopusdeploy_environment.ecs_example.id]
  name                                 = "Amazon ECS Cluster Deployment Target for data sources (OK to Delete)"
  region                               = "us-east-1"
  roles                                = ["Development Team"]
  tenanted_deployment_participation    = "Untenanted"
}

# A data source whose filters are all literal is read while the plan is made,
# before the target has been created, and so finds nothing. Naming the target in
# depends_on defers the read until after it exists.
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "all" {
  depends_on = [octopusdeploy_aws_ecs_cluster_deployment_target.example]
}

# the target with exactly this name
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "by_name" {
  name = octopusdeploy_aws_ecs_cluster_deployment_target.example.name
}

# every target whose name contains "Amazon ECS"
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "by_partial_name" {
  partial_name = "Amazon ECS"
  depends_on   = [octopusdeploy_aws_ecs_cluster_deployment_target.example]
}

# specific targets by ID
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "by_id" {
  ids = [octopusdeploy_aws_ecs_cluster_deployment_target.example.id]
}

# the targets that can deploy to one environment
data "octopusdeploy_aws_ecs_cluster_deployment_targets" "by_environment" {
  environments = [octopusdeploy_environment.ecs_example.id]
  depends_on   = [octopusdeploy_aws_ecs_cluster_deployment_target.example]
}

output "ecs_cluster_targets" {
  value = [
    for target in data.octopusdeploy_aws_ecs_cluster_deployment_targets.all.aws_ecs_cluster_deployment_targets : {
      name         = target.name
      id           = target.id
      cluster_name = target.cluster_name
      region       = target.region
      environments = target.environments
    }
  ]
}
