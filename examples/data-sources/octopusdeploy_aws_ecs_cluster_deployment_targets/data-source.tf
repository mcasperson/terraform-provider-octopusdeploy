data "octopusdeploy_aws_ecs_cluster_deployment_targets" "example" {
  environments = ["Environments-123", "Environments-321"]
  ids          = ["Machines-123"]
  name         = "Amazon ECS Cluster Deployment Target"
  partial_name = "Amazon ECS"
  skip         = 5
  take         = 100
}
