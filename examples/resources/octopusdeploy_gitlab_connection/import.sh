# Octopus never returns the application secret or the read token, so set them in
# the configuration before the first apply after an import.
terraform import [options] octopusdeploy_gitlab_connection.<name> <gitlab-connection-id>
