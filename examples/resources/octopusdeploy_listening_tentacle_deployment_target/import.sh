# In the space of the provider
terraform import [options] octopusdeploy_listening_tentacle_deployment_target.<name> <machine-id>

# A target in a space other than the one of the provider needs the ID of its space.
terraform import [options] octopusdeploy_listening_tentacle_deployment_target.<name> <space-id>:<machine-id>