# The built-in trigger is a setting of the project, so it is imported by the ID of the project
terraform import [options] octopusdeploy_built_in_trigger.<name> <project-id>

# A project in another space
terraform import [options] octopusdeploy_built_in_trigger.<name> <space-id>:<project-id>
