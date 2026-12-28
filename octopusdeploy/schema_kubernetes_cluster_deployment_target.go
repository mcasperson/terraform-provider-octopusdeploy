package octopusdeploy

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// validateParsableURL refuses a URL that can't be parsed, which can't be sent to
// Octopus. Octopus checks the rest.
func validateParsableURL(value interface{}, key string) ([]string, []error) {
	if _, err := url.Parse(value.(string)); err != nil {
		return nil, []error{fmt.Errorf("expected %q to be a valid URL: %w", key, err)}
	}
	return nil, nil
}

func expandKubernetesClusterDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	// Octopus trims the cluster URL as it stores it, so a configuration that writes white
	// space around it has to send the trimmed text or the stored value never equals the
	// configured one again.
	clusterURL, _ := url.Parse(strings.TrimSpace(d.Get("cluster_url").(string)))

	endpoint := machines.NewKubernetesEndpoint(clusterURL)

	if v, ok := d.GetOk("authentication"); ok {
		endpoint.Authentication = expandKubernetesStandardAuthentication(v)
	}

	if v, ok := d.GetOk("pod_authentication"); ok {
		endpoint.Authentication = expandKubernetesPodAuthentication(v)
	}

	if v, ok := d.GetOk("aws_account_authentication"); ok {
		endpoint.Authentication = expandKubernetesAwsAuthentication(v)
	}

	if v, ok := d.GetOk("azure_service_principal_authentication"); ok {
		endpoint.Authentication = expandKubernetesAzureAuthentication(v)
	}

	if v, ok := d.GetOk("certificate_authentication"); ok {
		endpoint.Authentication = expandKubernetesCertificateAuthentication(v)
	}

	if v, ok := d.GetOk("cluster_certificate"); ok {
		endpoint.ClusterCertificate = v.(string)
	}

	if v, ok := d.GetOk("cluster_certificate_path"); ok {
		endpoint.ClusterCertificatePath = v.(string)
	}

	if v, ok := d.GetOk("container"); ok {
		endpoint.Container = expandContainer(v)
	}

	if v, ok := d.GetOk("container_options"); ok {
		endpoint.ContainerOptions = v.(string)
	}

	if v, ok := d.GetOk("default_worker_pool_id"); ok {
		endpoint.DefaultWorkerPoolID = v.(string)
	}

	if v, ok := d.GetOk("gcp_account_authentication"); ok {
		endpoint.Authentication = expandKubernetesGcpAuthentication(v)
	}

	if v, ok := d.GetOk("namespace"); ok {
		endpoint.Namespace = v.(string)
	}

	if v, ok := d.GetOk("proxy_id"); ok {
		endpoint.ProxyID = v.(string)
	}

	if v, ok := d.GetOk("running_in_container"); ok {
		endpoint.RunningInContainer = v.(bool)
	}

	if v, ok := d.GetOk("skip_tls_verification"); ok {
		endpoint.SkipTLSVerification = v.(bool)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenKubernetesClusterDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)

	flattenedDeploymentTarget["cluster_certificate"] = endpointResource.ClusterCertificate
	flattenedDeploymentTarget["cluster_certificate_path"] = endpointResource.ClusterCertificatePath
	flattenedDeploymentTarget["container"] = flattenContainer(endpointResource.Container)
	flattenedDeploymentTarget["container_options"] = endpointResource.ContainerOptions
	flattenedDeploymentTarget["default_worker_pool_id"] = endpointResource.DefaultWorkerPoolID
	flattenedDeploymentTarget["namespace"] = endpointResource.Namespace
	flattenedDeploymentTarget["proxy_id"] = endpointResource.ProxyID
	flattenedDeploymentTarget["running_in_container"] = endpointResource.RunningInContainer
	flattenedDeploymentTarget["skip_tls_verification"] = endpointResource.SkipTLSVerification

	if endpointResource.ClusterURL != nil {
		flattenedDeploymentTarget["cluster_url"] = endpointResource.ClusterURL.String()
	}

	switch kubernetesAuthenticationType(endpointResource.Authentication) {
	case "KubernetesAws":
		flattenedDeploymentTarget["aws_account_authentication"] = flattenKubernetesAwsAuthentication(endpointResource.Authentication.(*machines.KubernetesAwsAuthentication))
	case "KubernetesAzure":
		flattenedDeploymentTarget["azure_service_principal_authentication"] = flattenKubernetesAzureAuthentication(endpointResource.Authentication.(*machines.KubernetesAzureAuthentication))
	case "KubernetesCertificate":
		flattenedDeploymentTarget["certificate_authentication"] = flattenKubernetesCertificateAuthentication(endpointResource.Authentication.(*machines.KubernetesCertificateAuthentication))
	case "KubernetesGoogleCloud":
		flattenedDeploymentTarget["gcp_account_authentication"] = flattenKubernetesGcpAuthentication(endpointResource.Authentication.(*machines.KubernetesGcpAuthentication))
	case "KubernetesStandard":
		flattenedDeploymentTarget["authentication"] = flattenKubernetesStandardAuthentication(endpointResource.Authentication.(*machines.KubernetesStandardAuthentication))
	case "KubernetesPodService":
		flattenedDeploymentTarget["pod_authentication"] = flattenKubernetesPodAuthentication(endpointResource.Authentication.(*machines.KubernetesPodAuthentication))
	case "None":
		flattenedDeploymentTarget["authentication"] = flattenKubernetesStandardAuthentication(endpointResource.Authentication.(*machines.KubernetesStandardAuthentication))
	}

	return flattenedDeploymentTarget
}

// kubernetesAuthenticationType returns an empty string when the target has no
// authentication, for which the client answers nil.
func kubernetesAuthenticationType(authentication machines.IKubernetesAuthentication) string {
	if authentication == nil {
		return ""
	}
	return authentication.GetAuthenticationType()
}

func getKubernetesClusterDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getKubernetesClusterDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["kubernetes_cluster_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of Kubernetes cluster deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getKubernetesClusterDeploymentTargetSchema() map[string]*schema.Schema {
	kubernetesClusterDeploymentTargetSchema := getDeploymentTargetSchema()

	kubernetesClusterDeploymentTargetSchema["authentication"] = &schema.Schema{
		Elem:         &schema.Resource{Schema: getKubernetesStandardAuthenticationSchema()},
		ExactlyOneOf: []string{"pod_authentication", "authentication", "aws_account_authentication", "azure_service_principal_authentication", "certificate_authentication", "gcp_account_authentication"},
		MaxItems:     1,
		MinItems:     0,
		Optional:     true,
		Type:         schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["pod_authentication"] = &schema.Schema{
		Elem:         &schema.Resource{Schema: getKubernetesPodAuthenticationSchema()},
		ExactlyOneOf: []string{"pod_authentication", "authentication", "aws_account_authentication", "azure_service_principal_authentication", "certificate_authentication", "gcp_account_authentication"},
		MaxItems:     1,
		MinItems:     0,
		Optional:     true,
		Type:         schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["aws_account_authentication"] = &schema.Schema{
		Elem:         &schema.Resource{Schema: getKubernetesAwsAuthenticationSchema()},
		ExactlyOneOf: []string{"pod_authentication", "authentication", "aws_account_authentication", "azure_service_principal_authentication", "certificate_authentication", "gcp_account_authentication"},
		MaxItems:     1,
		MinItems:     0,
		Optional:     true,
		Type:         schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["azure_service_principal_authentication"] = &schema.Schema{
		Elem:         &schema.Resource{Schema: getKubernetesAzureAuthenticationSchema()},
		ExactlyOneOf: []string{"pod_authentication", "authentication", "aws_account_authentication", "azure_service_principal_authentication", "certificate_authentication", "gcp_account_authentication"},
		MaxItems:     1,
		MinItems:     0,
		Optional:     true,
		Type:         schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["certificate_authentication"] = &schema.Schema{
		Elem:         &schema.Resource{Schema: getKubernetesCertificateAuthenticationSchema()},
		ExactlyOneOf: []string{"pod_authentication", "authentication", "aws_account_authentication", "azure_service_principal_authentication", "certificate_authentication", "gcp_account_authentication"},
		MaxItems:     1,
		MinItems:     0,
		Optional:     true,
		Type:         schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["cluster_certificate"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["cluster_certificate_path"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["cluster_url"] = &schema.Schema{
		Description: "The URL of the Kubernetes API, such as `https://cluster.example.com`.",
		Required:    true,
		Type:        schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["container"] = &schema.Schema{
		Computed: true,
		Elem:     &schema.Resource{Schema: getDeploymentActionContainerSchema()},
		Optional: true,
		Type:     schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["container_options"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["default_worker_pool_id"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["gcp_account_authentication"] = &schema.Schema{
		Elem:         &schema.Resource{Schema: getKubernetesGcpAuthenticationSchema()},
		ExactlyOneOf: []string{"pod_authentication", "authentication", "aws_account_authentication", "azure_service_principal_authentication", "certificate_authentication", "gcp_account_authentication"},
		MaxItems:     1,
		MinItems:     0,
		Optional:     true,
		Type:         schema.TypeList,
	}

	kubernetesClusterDeploymentTargetSchema["namespace"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["proxy_id"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	kubernetesClusterDeploymentTargetSchema["running_in_container"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeBool,
	}

	kubernetesClusterDeploymentTargetSchema["skip_tls_verification"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeBool,
	}

	return kubernetesClusterDeploymentTargetSchema
}

// getKubernetesClusterDeploymentTargetSchemaForResource adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getKubernetesClusterDeploymentTargetSchemaForResource() map[string]*schema.Schema {
	attributes := getKubernetesClusterDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	// Octopus stores the cluster URL trimmed and requires an absolute URI, and the
	// namespace trimmed and matched against a lowercase label pattern, so the plan has to
	// see the same value the configuration wrote or every apply leaves a permanent
	// difference behind.
	attributes["cluster_url"].ValidateDiagFunc = validateClusterURL
	attributes["cluster_url"].DiffSuppressFunc = suppressClusterURLDifference
	attributes["cluster_url"].Description = "The URL of the Kubernetes API, such as `https://cluster.example.com`. It has to be an absolute URI and must not carry credentials, which Octopus would store and answer back verbatim, putting the secret into the state. Octopus stores it trimmed, so surrounding white space is not significant."

	attributes["namespace"].ValidateDiagFunc = validateKubernetesNamespace
	attributes["namespace"].DiffSuppressFunc = suppressKubernetesNamespaceDifference
	attributes["namespace"].Description = "The default namespace that Kubernetes steps use when they do not name one. It has to be a lowercase RFC 1123 label, such as `production`, and Octopus stores it trimmed, so surrounding white space is not significant."

	// Octopus stores any text as the worker pool and only fails when a step runs, and it
	// answers the ID in its own casing.
	attributes["default_worker_pool_id"].ValidateDiagFunc = validateTargetWorkerPoolID
	attributes["default_worker_pool_id"].DiffSuppressFunc = suppressCaseDifference
	attributes["default_worker_pool_id"].Description = "The ID of the worker pool that steps for this target run on, such as `WorkerPools-1`. When this is left out, the pool that Octopus holds stays, and a new target has no pool, so its steps run on the default worker pool of the space. A step that names a worker pool other than the default one ignores this value."

	// Octopus trims these as it stores them, so a padded value would plan again on every
	// apply.
	attributes["cluster_certificate"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["cluster_certificate_path"].DiffSuppressFunc = suppressSurroundingWhiteSpace

	// Octopus ignores running_in_container and never answers it, so a configured value is
	// dropped and would plan again on every apply.
	attributes["running_in_container"].Deprecated = "Octopus ignores this value and does not answer it, so it has no effect. Remove it from the configuration."
	attributes["running_in_container"].DiffSuppressFunc = func(_, _, _ string, _ *schema.ResourceData) bool { return true }

	return attributes
}

func setKubernetesClusterDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.KubernetesEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"cluster_certificate":      endpointResource.ClusterCertificate,
		"cluster_certificate_path": endpointResource.ClusterCertificatePath,
	}); err != nil {
		return err
	}

	if err := d.Set("container", flattenContainer(endpointResource.Container)); err != nil {
		return fmt.Errorf("error setting container: %s", err)
	}

	if err := setAttributes(d, map[string]interface{}{
		"default_worker_pool_id": endpointResource.DefaultWorkerPoolID,
		"namespace":              endpointResource.Namespace,
		"proxy_id":               endpointResource.ProxyID,
		"running_in_container":   endpointResource.RunningInContainer,
		"skip_tls_verification":  endpointResource.SkipTLSVerification,
		"container_options":      endpointResource.ContainerOptions,
	}); err != nil {
		return err
	}

	if endpointResource.ClusterURL != nil {
		if err := d.Set("cluster_url", endpointResource.ClusterURL.String()); err != nil {
			return err
		}
	}

	// Only one kind of authentication is in use. Clearing the others shows a kind that
	// was changed in Octopus, and keeps a kind that was used before out of the state.
	authentication := map[string]interface{}{
		"authentication":                         nil,
		"pod_authentication":                     nil,
		"aws_account_authentication":             nil,
		"azure_service_principal_authentication": nil,
		"certificate_authentication":             nil,
		"gcp_account_authentication":             nil,
	}
	switch typed := endpointResource.Authentication.(type) {
	case *machines.KubernetesAwsAuthentication:
		authentication["aws_account_authentication"] = flattenKubernetesAwsAuthentication(typed)
	case *machines.KubernetesAzureAuthentication:
		authentication["azure_service_principal_authentication"] = flattenKubernetesAzureAuthentication(typed)
	case *machines.KubernetesCertificateAuthentication:
		authentication["certificate_authentication"] = flattenKubernetesCertificateAuthentication(typed)
	case *machines.KubernetesGcpAuthentication:
		authentication["gcp_account_authentication"] = flattenKubernetesGcpAuthentication(typed)
	case *machines.KubernetesStandardAuthentication:
		authentication["authentication"] = flattenKubernetesStandardAuthentication(typed)
	case *machines.KubernetesPodAuthentication:
		authentication["pod_authentication"] = flattenKubernetesPodAuthentication(typed)
	}
	for name, value := range authentication {
		if err := d.Set(name, value); err != nil {
			return fmt.Errorf("error setting %s: %s", name, err)
		}
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
