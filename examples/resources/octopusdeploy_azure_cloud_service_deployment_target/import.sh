# Importing needs a target that Octopus already holds, which means a server that
# still registers the AzureCloudService endpoint type - a current server refuses the
# create, so there is nothing to import.
terraform import [options] octopusdeploy_azure_cloud_service_deployment_target.<name> <machine-id>
