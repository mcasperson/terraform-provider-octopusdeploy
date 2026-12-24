# Octopus never returns the secret key, so the first plan after an import writes
# the configured secret back and only the next plan is empty.
# For a feed in another space than the provider's, put the ID of that space in front.
terraform import [options] octopusdeploy_aws_elastic_container_registry.<name> <feed-id>
terraform import [options] octopusdeploy_aws_elastic_container_registry.<name> <space-id>:<feed-id>
