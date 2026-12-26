# Only a server before 2026.2.4271 holds targets of this kind. Newer servers turned them
# into cloud regions: import those as octopusdeploy_cloud_region_deployment_target.
terraform import [options] octopusdeploy_azure_cloud_service_deployment_target.<name> <machine-id>
terraform import [options] octopusdeploy_azure_cloud_service_deployment_target.<name> <space-id>:<machine-id>
