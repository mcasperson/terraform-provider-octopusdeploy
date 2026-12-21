# A build information record is addressed by the identifier Octopus gave it,
# because the Octopus endpoint that serves it is scoped to the space alone.
terraform import [options] octopusdeploy_build_information.<name> <build-information-id>
terraform import octopusdeploy_build_information.checkout_1_0_0 BuildInformation-1
