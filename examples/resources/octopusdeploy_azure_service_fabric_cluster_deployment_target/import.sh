# The import ID is the target's own machine ID (Machines-n), and the target is
# looked for in the space the provider is configured for, so a target held in
# another space cannot be imported from here.
# Import reads back everything Octopus reports about the target except
# aad_user_credential_password, which Octopus never returns. Note that
# aad_client_credential_secret is the opposite: Octopus stores it as plain text
# and answers it from a read, so an import brings it into state. Plans mask it.
# Write roles and environments in the order Octopus reports them - roles
# alphabetically ignoring case, environment ids by number - and the first plan
# after an import is empty.
terraform import [options] octopusdeploy_azure_service_fabric_cluster_deployment_target.<name> <machine-id>
