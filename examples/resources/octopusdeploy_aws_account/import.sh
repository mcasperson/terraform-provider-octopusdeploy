# Octopus never returns the secret key, so the first plan after the import writes the
# configured secret_key. Name the environments, tenants and tenant_tags the account has.
terraform import [options] octopusdeploy_aws_account.<name> <account-id>

# An account in a space other than the one of the provider needs the ID of its space.
terraform import [options] octopusdeploy_aws_account.<name> <space-id>:<account-id>
