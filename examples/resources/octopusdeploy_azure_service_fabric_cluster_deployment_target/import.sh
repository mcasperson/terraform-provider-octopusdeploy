# A target in the space of the provider is imported by its ID, and one in another
# space by <space-id>:<machine-id>.
# Octopus never returns aad_user_credential_password, so an import cannot read
# it. Name it in the configuration, and the first plan afterwards sets it again.
terraform import [options] octopusdeploy_azure_service_fabric_cluster_deployment_target.<name> <machine-id>
terraform import [options] octopusdeploy_azure_service_fabric_cluster_deployment_target.<name> <space-id>:<machine-id>
