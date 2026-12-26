# A build information record is addressed by the identifier Octopus gave it. Put
# the ID of the space in front of it when that is not the space of the provider.
terraform import [options] octopusdeploy_build_information.<name> <build-information-id>
terraform import octopusdeploy_build_information.checkout_1_0_0 BuildInformation-1
terraform import octopusdeploy_build_information.checkout_in_tools Spaces-2:BuildInformation-3
