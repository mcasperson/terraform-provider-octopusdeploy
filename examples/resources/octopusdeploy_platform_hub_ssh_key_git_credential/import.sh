# Octopus never returns the private key or passphrase, so set them in the
# configuration before the first apply after an import.
terraform import [options] octopusdeploy_platform_hub_ssh_key_git_credential.<name> <git-credential-id>
