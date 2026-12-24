package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureServiceFabricClusterDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	endpoint := machines.NewAzureServiceFabricEndpoint()

	if v, ok := d.GetOk("aad_client_credential_secret"); ok {
		endpoint.AadClientCredentialSecret = v.(string)
	}

	if v, ok := d.GetOk("aad_credential_type"); ok {
		endpoint.AadCredentialType = v.(string)
	}

	if v, ok := d.GetOk("aad_user_credential_password"); ok {
		endpoint.AadUserCredentialPassword = core.NewSensitiveValue(v.(string))
	}

	if v, ok := d.GetOk("aad_user_credential_username"); ok {
		endpoint.AadUserCredentialUsername = v.(string)
	}

	if v, ok := d.GetOk("certificate_store_location"); ok {
		endpoint.CertificateStoreLocation = v.(string)
	}

	if v, ok := d.GetOk("certificate_store_name"); ok {
		endpoint.CertificateStoreName = v.(string)
	}

	if v, ok := d.GetOk("client_certificate_variable"); ok {
		endpoint.ClientCertificateVariable = v.(string)
	}

	if v, ok := d.GetOk("connection_endpoint"); ok {
		endpoint.ConnectionEndpoint = v.(string)
	}

	if v, ok := d.GetOk("security_mode"); ok {
		endpoint.SecurityMode = v.(string)
	}

	if v, ok := d.GetOk("server_certificate_thumbprint"); ok {
		endpoint.ServerCertificateThumbprint = v.(string)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenAzureServiceFabricClusterDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["aad_client_credential_secret"] = "" // See flattenEndpointWithoutSecrets
	flattenedDeploymentTarget["aad_credential_type"] = endpointResource.AadCredentialType
	flattenedDeploymentTarget["aad_user_credential_username"] = endpointResource.AadUserCredentialUsername
	flattenedDeploymentTarget["certificate_store_location"] = endpointResource.CertificateStoreLocation
	flattenedDeploymentTarget["certificate_store_name"] = endpointResource.CertificateStoreName
	flattenedDeploymentTarget["client_certificate_variable"] = endpointResource.ClientCertificateVariable
	flattenedDeploymentTarget["connection_endpoint"] = endpointResource.ConnectionEndpoint
	flattenedDeploymentTarget["security_mode"] = endpointResource.SecurityMode
	flattenedDeploymentTarget["server_certificate_thumbprint"] = endpointResource.ServerCertificateThumbprint
	return flattenedDeploymentTarget
}

func getAzureServiceFabricClusterDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getAzureServiceFabricClusterDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["azure_service_fabric_cluster_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of Azure service fabric cluster deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getAzureServiceFabricClusterDeploymentTargetSchema() map[string]*schema.Schema {
	azureServiceFabricClusterDeploymentTargetSchema := getDeploymentTargetSchema()

	azureServiceFabricClusterDeploymentTargetSchema["aad_client_credential_secret"] = &schema.Schema{
		Computed:    true,
		Description: "The client credential secret used when `aad_credential_type` is `ClientCredential`. Octopus stores this on the endpoint as plain text and answers it from a read, so it lands in state and an import picks it up. The data sources leave it empty, because Terraform can't mask one value of their results. Octopus trims it as it saves it.",
		Optional:    true,
		Sensitive:   true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["aad_credential_type"] = &schema.Schema{
		Computed:    true,
		Description: "How the target signs in to a secure cluster: `ClientCredential` or `UserCredential`. Omitting it selects `ClientCredential`, and any other value is refused while the request is deserialized. `security_mode = \"SecureAzureAD\"` requires `UserCredential` - Octopus refuses the other value with `'Azure AD Credential Type' must be equal to 'UserCredential'.`",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["aad_user_credential_password"] = &schema.Schema{
		Description: "The password for `aad_user_credential_username`, required when `security_mode` is `SecureAzureAD` - Octopus refuses a secure Azure AD target without it (`'Azure AD User Credential Password' must not be empty.`). Octopus never returns it, so an import cannot read it, and removing it from the configuration leaves the stored value in place because the next update is refused.",
		Optional:    true,
		Sensitive:   true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["aad_user_credential_username"] = &schema.Schema{
		Computed:    true,
		Description: "The username used to sign in to a secure cluster, required when `security_mode` is `SecureAzureAD` (`'Azure AD User Credential Username' must not be empty.`). Octopus trims it as it saves it, so a padded value never reaches an empty plan.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["certificate_store_location"] = &schema.Schema{
		Computed:    true,
		Description: "Where a step looks for the client certificate on the machine running the step, for example `LocalMachine`. Octopus checks nothing - any value round-trips - and hands `LocalMachine` to a step when this is empty.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["certificate_store_name"] = &schema.Schema{
		Computed:    true,
		Description: "The named certificate store on the machine running the step, for example `My`. Octopus checks nothing - any value round-trips - and hands `My` to a step when this is empty.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["client_certificate_variable"] = &schema.Schema{
		Computed:    true,
		Description: "The name of the Octopus variable holding the client certificate used to connect, required when `security_mode` is `SecureClientCertificate` (`'Client Cert Variable' must not be empty.`). Nothing checks that the variable exists while the target is saved - it is resolved when a step runs. Octopus trims it as it saves it.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["connection_endpoint"] = &schema.Schema{
		Description: "The cluster endpoint, for example `tcp://examplecluster.eastus.cloudapp.azure.com:19000`. Octopus requires it (`'Connection Endpoint' must not be empty.`) but checks nothing else about it - text that is not a URI is stored as given - and it is trimmed as it is saved, so a padded value never reaches an empty plan.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["security_mode"] = &schema.Schema{
		Computed:    true,
		Description: "How the target connects: `Unsecure`, `SecureClientCertificate` or `SecureAzureAD`; anything else is refused while the request is deserialized. Omitting it selects `Unsecure`. This decides which other attributes Octopus requires: a thumbprint for either secure mode, a client certificate variable for `SecureClientCertificate`, and the `UserCredential` type with a username and password for `SecureAzureAD`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["server_certificate_thumbprint"] = &schema.Schema{
		Computed:    true,
		Description: "The thumbprint Octopus expects from the cluster, required whenever `security_mode` is not `Unsecure` (`'Server Cert Thumbprint' must not be empty.`). Nothing checks that it is hexadecimal or that it matches the cluster. Octopus trims it as it saves it.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	return azureServiceFabricClusterDeploymentTargetSchema
}

func setAzureServiceFabricClusterDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.AzureServiceFabricEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"aad_client_credential_secret":  endpointResource.AadClientCredentialSecret,
		"aad_credential_type":           endpointResource.AadCredentialType,
		"aad_user_credential_username":  endpointResource.AadUserCredentialUsername,
		"certificate_store_location":    endpointResource.CertificateStoreLocation,
		"certificate_store_name":        endpointResource.CertificateStoreName,
		"client_certificate_variable":   endpointResource.ClientCertificateVariable,
		"connection_endpoint":           endpointResource.ConnectionEndpoint,
		"security_mode":                 endpointResource.SecurityMode,
		"server_certificate_thumbprint": endpointResource.ServerCertificateThumbprint,
	}); err != nil {
		return err
	}

	return setDeploymentTarget(ctx, d, deploymentTarget)
}
