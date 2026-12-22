# Octopus never returns a registry password, so importing an authenticated registry
# takes one apply to write it back before the plan is empty.
terraform import [options] octopusdeploy_azure_container_registry.<name> <feed-id>