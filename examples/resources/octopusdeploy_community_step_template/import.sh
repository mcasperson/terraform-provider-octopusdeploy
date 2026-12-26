# The ID is that of the installed step template, not that of the entry in the library.
# For a step template in the space of the provider
terraform import [options] octopusdeploy_community_step_template.<name> <step-template-id>

# For a step template in another space
terraform import [options] octopusdeploy_community_step_template.<name> <space-id>:<step-template-id>
