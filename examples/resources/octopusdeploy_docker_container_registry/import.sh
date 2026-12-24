# For a feed in another space than the provider's, put the ID of that space in front.
terraform import [options] octopusdeploy_docker_container_registry.<name> <feed-id>
terraform import [options] octopusdeploy_docker_container_registry.<name> <space-id>:<feed-id>
