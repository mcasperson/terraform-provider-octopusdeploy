package octopusdeploy

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandListeningTentacleDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	tentacleURL, _ := url.Parse(d.Get("tentacle_url").(string))
	thumbprint := d.Get("thumbprint").(string)

	endpoint := machines.NewListeningTentacleEndpoint(tentacleURL, thumbprint)

	// certificate_signature_algorithm is not sent: Octopus ignores it on a write and
	// answers it from the health of the tentacle.

	if v, ok := d.GetOk("proxy_id"); ok {
		endpoint.ProxyID = v.(string)
	}

	if v, ok := d.GetOk("tentacle_version_details"); ok {
		endpoint.TentacleVersionDetails = expandTentacleVersionDetails(v)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenListeningTentacleDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	// this schema exposes the endpoint as flat attributes, not an endpoint block,
	// and a key the schema does not declare makes the data source's Set fail
	delete(flattenedDeploymentTarget, "endpoint")
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["certificate_signature_algorithm"] = endpointResource.CertificateSignatureAlgorithm
	flattenedDeploymentTarget["proxy_id"] = endpointResource.ProxyID
	flattenedDeploymentTarget["tentacle_version_details"] = flattenTentacleVersionDetails(endpointResource.TentacleVersionDetails)
	flattenedDeploymentTarget["tentacle_url"] = urlString(endpointResource.URI)
	return flattenedDeploymentTarget
}

func getListeningTentacleDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getListeningTentacleDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["listening_tentacle_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of listening tentacle deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getListeningTentacleDeploymentTargetSchema() map[string]*schema.Schema {
	listeningTentacleDeploymentTargetSchema := map[string]*schema.Schema{
		"certificate_signature_algorithm": {
			Computed: true,
			Optional: true,
			Type:     schema.TypeString,
		},
		"environments": {
			Description: "A list of environment IDs associated with this listening tentacle.",
			Elem:        &schema.Schema{Type: schema.TypeString},
			Required:    true,
			MinItems:    1,
			Type:        schema.TypeList,
		},
		"has_latest_calamari": {
			Computed: true,
			Type:     schema.TypeBool,
		},
		"health_status": getHealthStatusSchema(),
		"id":            getIDSchema(),
		"is_disabled": {
			Computed:    true,
			Description: "Represents the disabled status of this deployment target.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"is_in_process": {
			Computed:    true,
			Description: "Represents the in-process status of this deployment target.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"machine_policy_id": {
			Computed:    true,
			Description: "The machine policy ID that is associated with this deployment target.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"name": getNameSchema(true),
		"operating_system": {
			Computed:    true,
			Description: "The operating system that is associated with this deployment target.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"proxy_id": {
			Computed:    true,
			Description: "The proxy ID that is associated with this deployment target.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"roles": {
			Description: "A list of role IDs that are associated with this deployment target.",
			Elem:        &schema.Schema{Type: schema.TypeString},
			MinItems:    1,
			Required:    true,
			Type:        schema.TypeList,
		},
		"shell_name": {
			Computed:    true,
			Description: "The shell name associated with this deployment target.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"shell_version": {
			Computed:    true,
			Description: "The shell version associated with this deployment target.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"space_id":                          getSpaceIDSchema(),
		"status":                            getStatusSchema(),
		"status_summary":                    getStatusSummarySchema(),
		"tenanted_deployment_participation": getTenantedDeploymentSchema(),
		"tenants":                           getTenantsSchema(),
		"tenant_tags":                       getTenantTagsSchema(),
		"tentacle_version_details": {
			Computed: true,
			Elem:     &schema.Resource{Schema: getTentacleVersionDetailsSchema()},
			Optional: true,
			Type:     schema.TypeList,
		},
		"tentacle_url": {
			Description:      "The tenant URL of this deployment target.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithHTTPS),
		},
		"thumbprint": {
			Description:      "The thumbprint of this deployment target.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
		},
		"uri": {
			Computed:    true,
			Description: "The URI of this deployment target.",
			Optional:    true,
			Type:        schema.TypeString,
			// ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithHTTPorHTTPS),
		},
	}
	ignoreConfiguredValues(listeningTentacleDeploymentTargetSchema, "certificate_signature_algorithm", "health_status", "is_in_process", "operating_system", "shell_name", "shell_version", "status", "status_summary", "uri")
	return listeningTentacleDeploymentTargetSchema
}

// getListeningTentacleDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getListeningTentacleDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getListeningTentacleDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["certificate_signature_algorithm"].Description = "The certificate signature algorithm Octopus reports for the tentacle, from the health of the target. Octopus never stores a configured value, so this is ignored."
	attributes["thumbprint"].Description = "The thumbprint of the certificate the tentacle uses. Octopus trims surrounding white space and keeps the case, and refuses anything that is not hexadecimal with `Thumbprints must only contain letters A to F and numbers.`"
	attributes["thumbprint"].ValidateDiagFunc = validateListeningTentacleThumbprint
	attributes["thumbprint"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["tentacle_url"].Description = "The HTTPS address the tentacle listens on, for example `https://hostname:10933/`. Octopus compares the first characters of the address, so it refuses anything that does not start with `https`, and it stores the address normalized - the host is lowercased, a port that matches the scheme is removed, and a trailing slash is added - so the plan ignores values that differ only in those ways."
	attributes["tentacle_url"].ValidateDiagFunc = validateListeningTentacleURL
	attributes["tentacle_url"].DiffSuppressFunc = suppressListeningTentacleURLNormalization

	// Octopus stores only upgrade_locked of this block; the other attributes report the
	// health of the tentacle and come back as Octopus answers them, whatever was configured.
	// The block schema is shared with the polling tentacle target and the endpoint block,
	// so only this resource marks the reported attributes.
	versionDetails := attributes["tentacle_version_details"].Elem.(*schema.Resource).Schema
	versionDetails["upgrade_locked"].Description = "Whether the tentacle is locked to its current version, so that it does not upgrade itself. Octopus stores this flag; the other attributes of this block report the health of the tentacle and cannot be set."
	ignoreConfiguredValues(versionDetails, "upgrade_required", "upgrade_suggested", "version")

	return attributes
}

// validateListeningTentacleThumbprint refuses what Octopus refuses during the apply: a
// thumbprint must contain only hexadecimal characters. Octopus trims surrounding white
// space and stores any length, so only the characters are checked.
var thumbprintHex = regexp.MustCompile(`^[A-Fa-f0-9]+$`)

func validateListeningTentacleThumbprint(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && !thumbprintHex.MatchString(strings.TrimSpace(text)) {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The thumbprint must be hexadecimal",
			Detail:        "Octopus stores a listening tentacle thumbprint only when it contains letters A to F and numbers, and answers \"Thumbprints must only contain letters A to F and numbers.\" for anything else.",
			AttributePath: path,
		}}
	}
	return nil
}

// validateListeningTentacleURL refuses what Octopus refuses during the apply. Octopus
// compares the first characters of the address as it stores it, so an address that does
// not start with "https" is refused even when the scheme means the same, and it cannot
// store an address without a host. The check this replaces lower-cased the scheme as it
// parsed, which let "HTTPS://host" through to a refusal during the apply.
func validateListeningTentacleURL(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}

	parsed, err := url.Parse(text)
	if err != nil || parsed.Scheme != "https" || !strings.HasPrefix(text, "https") {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The tentacle URL must be an HTTPS address",
			Detail:        "Octopus compares the first characters of the address, so it refuses anything that does not start with \"https\", including a scheme spelled \"HTTPS\" or \"httpsfoo\".",
			AttributePath: path,
		}}
	}

	if parsed.Host == "" {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The tentacle URL must name a host",
			Detail:        "Octopus cannot store an address without a host, so the value must look like \"https://hostname:10933/\".",
			AttributePath: path,
		}}
	}

	return nil
}

// suppressListeningTentacleURLNormalization keeps the address Octopus holds when the
// configured value differs only in a way Octopus normalizes as it stores it: white
// space around it, the case of the host, an explicit port that matches the scheme
// ("https://host:443" is stored as "https://host/"), or the slash added after the host
// when the address has no path. A value that differs in any other way is still planned.
func suppressListeningTentacleURLNormalization(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return sameListeningTentacleURL(oldValue, newValue)
}

func sameListeningTentacleURL(oldValue, newValue string) bool {
	old, err := url.Parse(strings.TrimSpace(oldValue))
	if err != nil {
		return false
	}
	normalized, err := url.Parse(strings.TrimSpace(newValue))
	if err != nil {
		return false
	}

	if !strings.EqualFold(old.Scheme, normalized.Scheme) ||
		!strings.EqualFold(old.Hostname(), normalized.Hostname()) ||
		listeningTentaclePort(old.Scheme, old.Port()) != listeningTentaclePort(normalized.Scheme, normalized.Port()) ||
		old.User.String() != normalized.User.String() ||
		old.RawQuery != normalized.RawQuery ||
		old.Fragment != normalized.Fragment {
		return false
	}

	oldPath, normalizedPath := old.Path, normalized.Path
	if oldPath == "" {
		oldPath = "/"
	}
	if normalizedPath == "" {
		normalizedPath = "/"
	}
	return oldPath == normalizedPath
}

// listeningTentaclePort removes a port that matches the scheme, which .NET drops as it
// parses the address.
func listeningTentaclePort(scheme, port string) string {
	if scheme == "https" && port == "443" {
		return ""
	}
	return port
}

func setListeningTentacleDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.ListeningTentacleEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"certificate_signature_algorithm": endpointResource.CertificateSignatureAlgorithm,
		"proxy_id":                        endpointResource.ProxyID,
		"tentacle_url":                    urlString(endpointResource.URI),
	}); err != nil {
		return err
	}

	if err := d.Set("tentacle_version_details", flattenTentacleVersionDetails(endpointResource.TentacleVersionDetails)); err != nil {
		return fmt.Errorf("error setting tentacle_version_details: %s", err)
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
