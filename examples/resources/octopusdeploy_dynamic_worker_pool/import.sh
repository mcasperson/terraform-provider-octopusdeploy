# For a worker pool in another space than the provider's, put the ID of that space in front.
terraform import [options] octopusdeploy_dynamic_worker_pool.<name> <worker-pool-id>
terraform import [options] octopusdeploy_dynamic_worker_pool.<name> <space-id>:<worker-pool-id>
