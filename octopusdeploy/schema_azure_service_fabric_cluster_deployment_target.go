package octopusdeploy

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureServiceFabricClusterDeploymentTarget(d *schema.ResourceData) *serviceFabricTarget {
	text := func(name string) string { return strings.TrimSpace(d.Get(name).(string)) }

	endpoint := machines.NewAzureServiceFabricEndpoint()
	endpoint.AadClientCredentialSecret = text("aad_client_credential_secret")
	endpoint.AadCredentialType = canonicalOption(serviceFabricCredentialTypes, text("aad_credential_type"))
	endpoint.AadUserCredentialUsername = text("aad_user_credential_username")
	endpoint.CertificateStoreLocation = text("certificate_store_location")
	endpoint.CertificateStoreName = text("certificate_store_name")
	endpoint.ClientCertificateVariable = text("client_certificate_variable")
	endpoint.ConnectionEndpoint = text("connection_endpoint")
	endpoint.SecurityMode = canonicalOption(serviceFabricSecurityModes, text("security_mode"))
	endpoint.ServerCertificateThumbprint = text("server_certificate_thumbprint")
	if endpoint.SecurityMode == "" {
		endpoint.SecurityMode = serviceFabricUnsecure
	}

	// Octopus trims the password when it creates a target, but not when it changes one.
	if password := text("aad_user_credential_password"); password != "" {
		endpoint.AadUserCredentialPassword = core.NewSensitiveValue(password)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return &serviceFabricTarget{DeploymentTarget: deploymentTarget, DefaultWorkerPoolID: text("default_worker_pool_id")}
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
		Description: "A client credential secret. Octopus does not use it, because it only signs in with `aad_credential_type = \"UserCredential\"`, and stores it as plain text that everyone who can see the target can read. Do not set it; the provider warns about it. When this is left out, a secret that Octopus holds is removed. The data sources leave it empty, because Terraform can't mask one value of their results.",
		Optional:    true,
		Sensitive:   true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["aad_credential_type"] = &schema.Schema{
		Computed:    true,
		Description: "How the target signs in to Azure AD: `ClientCredential` or `UserCredential`. A new target gets `ClientCredential` when this is left out, but `security_mode = \"SecureAzureAD\"` only works with `UserCredential`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["aad_user_credential_password"] = &schema.Schema{
		Description: "The password for `aad_user_credential_username`, required when `security_mode` is `SecureAzureAD`. White space around it is removed. Octopus never returns it, so an import cannot read it. After an import, an update keeps the stored password while the configuration does not name one, and refuses a new `connection_endpoint` until it does, because the cluster decides where Octopus signs in. A password that was removed in Octopus is planned again.",
		Optional:    true,
		Sensitive:   true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["aad_user_credential_username"] = &schema.Schema{
		Computed:    true,
		Description: "The username used to sign in to a secure cluster, required when `security_mode` is `SecureAzureAD`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["certificate_store_location"] = &schema.Schema{
		Computed:    true,
		Description: "The certificate store location on the worker or server that runs the step, for example `CurrentUser`. A step uses `LocalMachine` when this is empty. Octopus does not check the value.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["certificate_store_name"] = &schema.Schema{
		Computed:    true,
		Description: "The name of the certificate store on the worker or server that runs the step. A step uses `My` when this is empty. Octopus does not check the value.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["client_certificate_variable"] = &schema.Schema{
		Computed:    true,
		Description: "The **ID of a certificate** in the Octopus certificate library, such as `octopusdeploy_certificate.example.id`, required when `security_mode` is `SecureClientCertificate`. Despite the name, the name of a variable does not work: health checks and deployments to the target then fail with `Could not find certificate with ID`. Octopus accepts any text, so the provider warns about a value that is not the ID of a certificate in the space. The certificate also has to be installed on the worker or server that runs the step.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["connection_endpoint"] = &schema.Schema{
		Description: "The endpoint of the cluster, for example `tcp://examplecluster.eastus.cloudapp.azure.com:19000`. Octopus does not check that it is an address.",
		Required:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["security_mode"] = &schema.Schema{
		Computed:    true,
		Description: "How Octopus connects to the cluster: `Unsecure`, `SecureClientCertificate` or `SecureAzureAD`. A new target gets `Unsecure` when this is left out or empty, also when credentials are set. An existing target keeps its mode, so removing this does not switch off the security; set it to `Unsecure` for that.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	azureServiceFabricClusterDeploymentTargetSchema["server_certificate_thumbprint"] = &schema.Schema{
		Computed:    true,
		Description: "The thumbprint of the certificate of the cluster, required unless `security_mode` is `Unsecure`. Octopus stores any text, so the provider warns about a value that does not have 40 hexadecimal digits.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	return azureServiceFabricClusterDeploymentTargetSchema
}

// getAzureServiceFabricClusterDeploymentTargetResourceSchema adds what only makes sense
// for a configuration to the schema that the data source uses as well.
func getAzureServiceFabricClusterDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getAzureServiceFabricClusterDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["default_worker_pool_id"] = &schema.Schema{
		Computed:         true,
		Description:      "The ID of the worker pool that health checks and steps for this target run on. When this is left out, the pool that Octopus holds stays. Use `\"\"` to remove it. Octopus does not check that the pool exists, so the provider warns when it does not find it.",
		DiffSuppressFunc: suppressCaseDifference,
		Optional:         true,
		Type:             schema.TypeString,
	}

	for _, name := range []string{"aad_user_credential_username", "certificate_store_location", "certificate_store_name", "client_certificate_variable", "server_certificate_thumbprint"} {
		attributes[name].DiffSuppressFunc = suppressSurroundingWhiteSpace
		attributes[name].ValidateDiagFunc = refuseDateText
	}
	attributes["client_certificate_variable"].DiffSuppressFunc = suppressSameOption
	attributes["server_certificate_thumbprint"].ValidateDiagFunc = warnAboutThumbprint
	attributes["connection_endpoint"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["connection_endpoint"].ValidateDiagFunc = validateAll(refuseBlankText, refuseDateText)
	attributes["security_mode"].DiffSuppressFunc = suppressSameOption
	attributes["security_mode"].ValidateDiagFunc = validateOption(serviceFabricSecurityModes)
	attributes["aad_credential_type"].DiffSuppressFunc = suppressSameOption
	attributes["aad_credential_type"].ValidateDiagFunc = validateOption(serviceFabricCredentialTypes)

	// Nothing uses the secret, so one that is not in the configuration should not stay.
	attributes["aad_client_credential_secret"].Computed = false
	attributes["aad_client_credential_secret"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["aad_user_credential_password"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	return attributes
}

func setAzureServiceFabricClusterDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *serviceFabricTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.AzureServiceFabricEndpoint](deploymentTarget.DeploymentTarget)
	if err != nil {
		return err
	}

	attributes := map[string]interface{}{
		"aad_client_credential_secret":  endpointResource.AadClientCredentialSecret,
		"aad_credential_type":           endpointResource.AadCredentialType,
		"aad_user_credential_username":  endpointResource.AadUserCredentialUsername,
		"certificate_store_location":    endpointResource.CertificateStoreLocation,
		"certificate_store_name":        endpointResource.CertificateStoreName,
		"client_certificate_variable":   endpointResource.ClientCertificateVariable,
		"connection_endpoint":           endpointResource.ConnectionEndpoint,
		"default_worker_pool_id":        deploymentTarget.DefaultWorkerPoolID,
		"security_mode":                 endpointResource.SecurityMode,
		"server_certificate_thumbprint": endpointResource.ServerCertificateThumbprint,
	}
	// Octopus never answers the password, but it says whether there is one.
	if password := endpointResource.AadUserCredentialPassword; password == nil || !password.HasValue {
		attributes["aad_user_credential_password"] = ""
	}
	if err := setAttributes(d, attributes); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget.DeploymentTarget)
}
