# A gateway is addressed by its own identifier, so the provider must be
# configured with the space the gateway belongs to before it can be imported. The
# authentication token is not recovered by an import, because Octopus answers with
# it only while a gateway is being registered.
terraform import [options] octopusdeploy_argocd_gateway.<name> <argocd-gateway-id>
terraform import octopusdeploy_argocd_gateway.production ArgoCDGateways-1
