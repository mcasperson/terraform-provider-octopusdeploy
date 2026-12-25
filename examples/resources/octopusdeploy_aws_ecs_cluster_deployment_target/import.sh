terraform import [options] octopusdeploy_aws_ecs_cluster_deployment_target.<name> <machine-id>

# A target in a space other than the one of the provider needs the ID of its space.
terraform import [options] octopusdeploy_aws_ecs_cluster_deployment_target.<name> <space-id>:<machine-id>
