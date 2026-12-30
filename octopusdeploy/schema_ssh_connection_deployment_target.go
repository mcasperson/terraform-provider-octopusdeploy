package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandSSHConnectionDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	host := d.Get("host").(string)
	port := d.Get("port").(int)
	fingerprint := d.Get("fingerprint").(string)

	endpoint := internal.NewSSHEndpoint(host, port, fingerprint)

	if v, ok := d.GetOk("account_id"); ok {
		endpoint.AccountID = v.(string)
	}

	if v, ok := d.GetOk("dot_net_core_platform"); ok {
		endpoint.DotNetCorePlatform = v.(string)
	}

	if v, ok := d.GetOk("proxy_id"); ok {
		endpoint.ProxyID = v.(string)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenSSHConnectionDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["account_id"] = endpointResource.AccountID
	flattenedDeploymentTarget["dot_net_core_platform"] = endpointResource.DotNetCorePlatform
	flattenedDeploymentTarget["fingerprint"] = endpointResource.Fingerprint
	flattenedDeploymentTarget["host"] = endpointResource.Host
	flattenedDeploymentTarget["proxy_id"] = endpointResource.ProxyID
	flattenedDeploymentTarget["port"] = endpointResource.Port
	return flattenedDeploymentTarget
}

func getSSHConnectionDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getSSHConnectionDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["ssh_connection_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of SSH connection deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getSSHConnectionDeploymentTargetSchema() map[string]*schema.Schema {
	sshConnectionDeploymentTargetSchema := getDeploymentTargetSchema()

	sshConnectionDeploymentTargetSchema["account_id"] = &schema.Schema{
		Required: true,
		Type:     schema.TypeString,
	}

	sshConnectionDeploymentTargetSchema["dot_net_core_platform"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	sshConnectionDeploymentTargetSchema["fingerprint"] = &schema.Schema{
		Required: true,
		Type:     schema.TypeString,
	}

	sshConnectionDeploymentTargetSchema["host"] = &schema.Schema{
		Required: true,
		Type:     schema.TypeString,
		ValidateDiagFunc: validation.ToDiagFunc(func(value interface{}, key string) ([]string, []error) {
			if err := internal.ValidateSSHHost(value.(string)); err != nil {
				return nil, []error{fmt.Errorf("invalid %s: %w", key, err)}
			}
			return nil, nil
		}),
	}

	sshConnectionDeploymentTargetSchema["port"] = &schema.Schema{
		Default:  22,
		Optional: true,
		Type:     schema.TypeInt,
		// Octopus stores a higher port, and then can't answer the list of deployment targets any more
		ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(1, 65535)),
	}

	sshConnectionDeploymentTargetSchema["proxy_id"] = &schema.Schema{
		Optional: true,
		Type:     schema.TypeString,
	}

	return sshConnectionDeploymentTargetSchema
}

// getSSHConnectionDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getSSHConnectionDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getSSHConnectionDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["account_id"].Description = "The ID of the SSH key account used to connect to the target. Octopus refuses an account it does not hold."
	attributes["account_id"].ValidateDiagFunc = refuseBlankOrPaddedID
	attributes["account_id"].DiffSuppressFunc = suppressCaseDifference
	attributes["dot_net_core_platform"].Description = "The .NET Core platform of the target, such as `linux-x64`. Octopus trims surrounding white space and stores any other text, so a padded value is refused."
	attributes["dot_net_core_platform"].ValidateDiagFunc = refuseBlankOrPaddedText
	attributes["dot_net_core_platform"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["fingerprint"].Description = "The fingerprint of the target's SSH host key, such as `SHA256:...` or a colon-separated hex value. Octopus trims surrounding white space and refuses a fingerprint over 50 characters, so both are refused here."
	attributes["fingerprint"].ValidateDiagFunc = validateSSHDeploymentTargetFingerprint
	attributes["proxy_id"].Description = "The ID of the proxy used to connect to the target. Octopus refuses a proxy it does not hold."
	attributes["proxy_id"].ValidateDiagFunc = refuseBlankOrPaddedID
	attributes["proxy_id"].DiffSuppressFunc = suppressCaseDifference
	return attributes
}

// validateSSHDeploymentTargetFingerprint mirrors SshEndpointMapper and
// SshEndpointValidator: the fingerprint is trimmed before storing and capped
// at 50 characters, so a padded, blank or over-long value applies and then
// diverges from the configuration, or fails only during the apply.
func validateSSHDeploymentTargetFingerprint(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok {
		switch {
		case strings.TrimSpace(text) == "":
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The fingerprint must not be blank", AttributePath: path}}
		case strings.TrimSpace(text) != text:
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The fingerprint must not have leading or trailing white space", AttributePath: path}}
		case len(text) > 50:
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The fingerprint must be at most 50 characters", AttributePath: path}}
		}
	}
	return nil
}

func refuseBlankOrPaddedText(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok {
		switch {
		case strings.TrimSpace(text) == "":
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The value must not be blank", AttributePath: path}}
		case strings.TrimSpace(text) != text:
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The value must not have leading or trailing white space", AttributePath: path}}
		}
	}
	return nil
}

func refuseBlankOrPaddedID(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok {
		switch {
		case strings.TrimSpace(text) == "":
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The ID must not be blank", AttributePath: path}}
		case strings.TrimSpace(text) != text:
			return diag.Diagnostics{{Severity: diag.Error, Summary: "The ID must not have leading or trailing white space", AttributePath: path}}
		}
	}
	return nil
}

func setSSHConnectionDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.SSHEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"account_id":            endpointResource.AccountID,
		"dot_net_core_platform": endpointResource.DotNetCorePlatform,
		"fingerprint":           endpointResource.Fingerprint,
		"host":                  endpointResource.Host,
		"port":                  endpointResource.Port,
		"proxy_id":              endpointResource.ProxyID,
	}); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
