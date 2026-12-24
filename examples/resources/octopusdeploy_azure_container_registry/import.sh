# Octopus never returns a registry password, so importing an authenticated registry
# takes one apply to write it back before the plan is empty.
# For a feed in another space than the provider's, put the ID of that space in front.
terraform import [options] octopusdeploy_azure_container_registry.<name> <feed-id>
terraform import [options] octopusdeploy_azure_container_registry.<name> <space-id>:<feed-id>
