# The import ID is the account's own ID when the account is in the space the provider
# is configured for. For an account in another space, put the ID of that space in
# front of it, separated by a colon.
# Import reads back everything Octopus reports about the account except
# session_duration, which Octopus answers as text and the provider cannot store as a
# number. The first plan after the import writes the configured session_duration
# back, and the plan after that is empty.
terraform import [options] octopusdeploy_aws_openid_connect_account.<name> <account-id>
terraform import [options] octopusdeploy_aws_openid_connect_account.<name> <space-id>:<account-id>
