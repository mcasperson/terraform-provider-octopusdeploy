# The import ID is the account's own ID, and the account is looked for in the space
# the provider is configured for, so an account held in another space cannot be
# imported from here.
#
# Import reads back everything Octopus reports about the account: the three GUIDs,
# the audience - which Octopus defaults to api://AzureADTokenExchange for an account
# that names none, and always reports - the Azure environment and both endpoints, the
# subject keys, and the environment, tenant and tenant-tag scope. A configuration
# that names the same values plans empty straight after the import.
terraform import [options] octopusdeploy_azure_openid_connect.<name> <account-id>
