# The authentication token is not recovered by an import, because Octopus answers
# with it only while a gateway is being registered.

# A gateway in the space the provider is configured for
terraform import [options] octopusdeploy_argocd_gateway.<name> <argocd-gateway-id>

# A gateway in another space
terraform import [options] octopusdeploy_argocd_gateway.<name> <space-id>:<argocd-gateway-id>
