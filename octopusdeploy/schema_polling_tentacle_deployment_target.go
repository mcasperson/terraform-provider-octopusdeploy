package octopusdeploy

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandPollingTentacleDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	tentacleURL, _ := url.Parse(d.Get("tentacle_url").(string))
	thumbprint := d.Get("thumbprint").(string)

	endpoint := machines.NewPollingTentacleEndpoint(tentacleURL, thumbprint)

	// certificate_signature_algorithm is not sent: Octopus ignores it on a write and
	// answers it from the health of the tentacle.

	if v, ok := d.GetOk("tentacle_version_details"); ok {
		endpoint.TentacleVersionDetails = expandTentacleVersionDetails(v)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenPollingTentacleDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["certificate_signature_algorithm"] = endpointResource.CertificateSignatureAlgorithm
	flattenedDeploymentTarget["tentacle_version_details"] = flattenTentacleVersionDetails(endpointResource.TentacleVersionDetails)
	flattenedDeploymentTarget["tentacle_url"] = urlString(endpointResource.URI)
	return flattenedDeploymentTarget
}

func getPollingTentacleDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getPollingTentacleDeploymentTargetSchemaForDataSource()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["polling_tentacle_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of polling tentacle deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getPollingTentacleDeploymentTargetSchemaForDataSource() map[string]*schema.Schema {
	return getPollingTentacleDeploymentTargetSchema(nil)
}

func getPollingTentacleDeploymentTargetSchemaForResource() map[string]*schema.Schema {
	attributes := getPollingTentacleDeploymentTargetSchema(getPollingURIDiffSuppressFunc())
	guardDeploymentTargetSchema(attributes)

	attributes["certificate_signature_algorithm"].Description = "The certificate signature algorithm Octopus reports for the tentacle, from the health of the target. Octopus never stores a configured value, so this is ignored."
	ignoreConfiguredValues(attributes, "certificate_signature_algorithm")

	attributes["thumbprint"].Description = "The thumbprint of the certificate the tentacle uses. Octopus trims surrounding white space and keeps the case, and refuses anything that is not hexadecimal with `Thumbprints must only contain letters A to F and numbers.`"
	attributes["thumbprint"].ValidateDiagFunc = validateListeningTentacleThumbprint
	attributes["thumbprint"].DiffSuppressFunc = suppressSurroundingWhiteSpace

	attributes["tentacle_url"].Description = "The polling subscription URI that this tentacle uses to queue messages, for example `poll://abcdef0123456789/`. Octopus checks the scheme case-sensitively, so it must start with `poll://`, and stores the host lower-case."
	attributes["tentacle_url"].ValidateDiagFunc = validatePollingTentacleURI
	attributes["tentacle_url"].DiffSuppressFunc = suppressPollingTentacleURI

	// Octopus stores only upgrade_locked of this block; the other attributes report the
	// health of the tentacle and come back as Octopus answers them, whatever was configured.
	// The block schema is shared with the listening tentacle target and the endpoint block,
	// so only this resource marks the reported attributes.
	versionDetails := attributes["tentacle_version_details"].Elem.(*schema.Resource).Schema
	versionDetails["upgrade_locked"].Description = "Whether the tentacle is locked to its current version, so that it does not upgrade itself. Octopus stores this flag; the other attributes of this block report the health of the tentacle and cannot be set."
	ignoreConfiguredValues(versionDetails, "upgrade_required", "upgrade_suggested", "version")

	return attributes
}

// validatePollingTentacleURI refuses what Octopus refuses during the apply, and what it
// stores but can never use. The scheme check is case-sensitive on the raw text, so
// "POLL://" and "pollfoo://" fail while "poll:/" and "poll:///" store as-is; a port
// above 65535 or a non-numeric port answers a 500. Surrounding white space is allowed
// because Octopus trims the value before checking it.
func validatePollingTentacleURI(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "poll://") {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The tentacle URL must use the poll scheme",
			Detail:        "Octopus checks the scheme case-sensitively, so the value must start with `poll://`.",
			AttributePath: path,
		}}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "poll" || parsed.Host == "" {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The tentacle URL must name a host",
			Detail:        "The value must look like `poll://abcdef0123456789/`.",
			AttributePath: path,
		}}
	}
	if _, port, found := strings.Cut(parsed.Host, ":"); found {
		number, parseErr := strconv.Atoi(port)
		if parseErr != nil || number > 65535 {
			return diag.Diagnostics{{
				Severity:      diag.Error,
				Summary:       "The tentacle URL names an invalid port",
				Detail:        fmt.Sprintf("Octopus accepts ports up to 65535 and fails with an internal error above it; the value names port %q.", port),
				AttributePath: path,
			}}
		}
	}
	return nil
}

// suppressPollingTentacleURI keeps the address Octopus holds when the configured value
// differs only in white space around it or in case: Octopus trims the value and
// lowercases the host as it stores it.
func suppressPollingTentacleURI(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return strings.EqualFold(strings.TrimSpace(oldValue), strings.TrimSpace(newValue))
}

func getPollingTentacleDeploymentTargetSchema(tentacleURLDiffSuppress schema.SchemaDiffSuppressFunc) map[string]*schema.Schema {
	pollingTentacleDeploymentTargetSchema := getDeploymentTargetSchema()

	// Unlike the other targets that share the schema, a tentacle is identified by its thumbprint.
	pollingTentacleDeploymentTargetSchema["thumbprint"] = &schema.Schema{
		Computed: true,
		Optional: true,
		Type:     schema.TypeString,
	}

	pollingTentacleDeploymentTargetSchema["certificate_signature_algorithm"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	pollingTentacleDeploymentTargetSchema["tentacle_version_details"] = &schema.Schema{
		Computed: true,
		Elem:     &schema.Resource{Schema: getTentacleVersionDetailsSchema()},
		Optional: true,
		Type:     schema.TypeList,
	}

	pollingTentacleDeploymentTargetSchema["tentacle_url"] = &schema.Schema{
		Description:           "The polling subscription URI that this tentacle uses to queue messages. Casing is not significant; Octopus Server stores the URI with a lowercase host.",
		Required:              true,
		Type:                  schema.TypeString,
		DiffSuppressFunc:      tentacleURLDiffSuppress,
		DiffSuppressOnRefresh: tentacleURLDiffSuppress != nil,
		ValidateDiagFunc:      validation.ToDiagFunc(validateParsableURL),
	}

	return pollingTentacleDeploymentTargetSchema
}

func setPollingTentacleDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.PollingTentacleEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := d.Set("certificate_signature_algorithm", endpointResource.CertificateSignatureAlgorithm); err != nil {
		return err
	}

	if err := d.Set("tentacle_version_details", flattenTentacleVersionDetails(endpointResource.TentacleVersionDetails)); err != nil {
		return fmt.Errorf("error setting tentacle_version_details: %s", err)
	}

	if err := d.Set("tentacle_url", urlString(endpointResource.URI)); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
