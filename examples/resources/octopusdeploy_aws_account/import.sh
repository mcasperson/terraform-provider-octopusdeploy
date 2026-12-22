# The import ID is the account's own ID, and the account is looked for in the space
# the provider is configured for, so an account held in another space cannot be
# imported from here - Terraform reports "Cannot import non-existent remote object".
# Octopus never returns the secret key, so the first plan after the import writes the
# configured secret_key back.
terraform import [options] octopusdeploy_aws_account.<name> <account-id>
