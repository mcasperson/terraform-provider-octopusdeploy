package octopusdeploy

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The Kubernetes agent target is the one target of the family whose endpoint the
// configuration writes: a polling URI, a thumbprint, a communication mode, a default
// namespace and an upgrade lock. Octopus normalises the URI as it stores it, and it
// answers the lists in an order of its own, so the plan has to see the same value the
// configuration wrote or every apply leaves a permanent difference behind.

// thumbprintPattern mirrors Octopus, which refuses anything else with "Thumbprints
// must only contain letters A to F and numbers." Lower case is accepted and stored as
// written, and no length is checked.
var thumbprintPattern = regexp.MustCompile(`^[A-Fa-f0-9]+$`)

// validatePollingURI mirrors the PollingTentacleEndpointValidator of Octopus: the URI
// has to parse, and its text has to start with "poll" once the white space around it
// is removed. Anything else is refused during the apply with a message that only makes
// sense at the terminal, so refuse it here instead.
//
// Two shapes Octopus accepts but the plan cannot live with are refused as well: a URI
// with credentials, which Octopus stores and answers verbatim, putting the secret into
// the state for no reason (a polling URI authenticates the agent with its thumbprint),
// and a URI without a host, which Octopus stores with an empty path ("poll:///") that
// never equals the configured value again.
func validatePollingURI(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       fmt.Sprintf("expected %q to be a valid URL: %s", path, err),
			AttributePath: path,
		}}
	}
	if !strings.HasPrefix(strings.TrimSpace(text), "poll") {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "A Kubernetes agent URI has to be a polling URI that looks like 'poll://<subscription-id>/'",
			Detail:        fmt.Sprintf("Octopus stores %q and refuses it, because a polling URI has to start with \"poll\".", text),
			AttributePath: path,
		}}
	}
	if parsed.User != nil {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "A polling URI must not carry credentials",
			Detail:        fmt.Sprintf("Octopus stores %q as written and answers it back verbatim, so a username or password in the URI would end up in the Terraform state. A polling URI authenticates the agent with its thumbprint.", text),
			AttributePath: path,
		}}
	}
	if parsed.Host == "" {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "A polling URI has to name a host",
			Detail:        fmt.Sprintf("Octopus stores %q as \"poll:///\", which no later plan will ever equal. A polling URI looks like 'poll://<subscription-id>/'.", text),
			AttributePath: path,
		}}
	}
	return nil
}

// validateThumbprint mirrors the two refusals of Octopus for the thumbprint of a
// Kubernetes agent.
func validateThumbprint(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	if strings.TrimSpace(text) == "" {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "Please provide a thumbprint for this machine.",
			AttributePath: path,
		}}
	}
	if !thumbprintPattern.MatchString(text) {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "Thumbprints must only contain letters A to F and numbers.",
			AttributePath: path,
		}}
	}
	return nil
}

// suppressPollingURIDifference compares two polling URIs the way Octopus stores them.
// It lower-cases the host, appends the slash that an empty path is missing and removes
// the white space around the text, so the spellings the terminal writes and the ones
// Octopus answers are the same value. The path, the query and the fragment keep their
// case, because Octopus stores them as written.
func suppressPollingURIDifference(_, old, new string, _ *schema.ResourceData) bool {
	oldNormalized, oldOK := normalizePollingURI(old)
	newNormalized, newOK := normalizePollingURI(new)
	if !oldOK || !newOK {
		return strings.EqualFold(old, new)
	}
	return oldNormalized == newNormalized
}

func normalizePollingURI(text string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(text))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), true
}

// keepUnnamedKubernetesAgentValues extends keepUnnamedTargetValues with the two
// attributes only this endpoint holds: a write that leaves them out would clear the
// lock and the namespace Octopus stores.
func keepUnnamedKubernetesAgentValues(config cty.Value, target *machines.DeploymentTarget, current *machines.DeploymentTarget) {
	keepUnnamedTargetValues(config, target, current)

	unnamed := func(name string) bool { return configuredValue(config, name).IsNull() }
	endpoint, ok := target.Endpoint.(*machines.KubernetesTentacleEndpoint)
	currentEndpoint, currentOK := current.Endpoint.(*machines.KubernetesTentacleEndpoint)
	if !ok || !currentOK {
		return
	}
	if unnamed("upgrade_locked") {
		endpoint.UpgradeLocked = currentEndpoint.UpgradeLocked
	}
	if unnamed("default_namespace") {
		endpoint.DefaultNamespace = currentEndpoint.DefaultNamespace
	}
}

// setKubernetesAgentDeploymentTarget writes the target to the state. The lists keep
// the spelling and the order of the state while Octopus holds the same members, and
// the URI keeps the spelling of the configuration, because the suppressor of the
// attribute answers the normalised ones as equal.
func setKubernetesAgentDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpoint, err := internal.AsEndpoint[*machines.KubernetesTentacleEndpoint](deploymentTarget.GetID(), deploymentTarget.Endpoint)
	if err != nil {
		return err
	}
	if endpoint.TentacleEndpointConfiguration == nil {
		return fmt.Errorf("Octopus answered %s with a Kubernetes agent endpoint that holds no configuration", deploymentTarget.GetID())
	}

	attributes := map[string]interface{}{
		"is_disabled":                       deploymentTarget.IsDisabled,
		"machine_policy_id":                 deploymentTarget.MachinePolicyID,
		"name":                              deploymentTarget.Name,
		"space_id":                          deploymentTarget.SpaceID,
		"tenanted_deployment_participation": deploymentTarget.TenantedDeploymentMode,
		"thumbprint":                        endpoint.TentacleEndpointConfiguration.Thumbprint,
		"uri":                               urlString(endpoint.TentacleEndpointConfiguration.URI),
		"communication_mode":                endpoint.TentacleEndpointConfiguration.CommunicationMode,
		"default_namespace":                 endpoint.DefaultNamespace,
		"upgrade_locked":                    endpoint.UpgradeLocked,
	}
	if endpoint.KubernetesAgentDetails != nil {
		attributes["agent_version"] = endpoint.KubernetesAgentDetails.AgentVersion
		attributes["agent_tentacle_version"] = endpoint.KubernetesAgentDetails.TentacleVersion
		attributes["agent_upgrade_status"] = endpoint.KubernetesAgentDetails.UpgradeStatus
		attributes["agent_helm_release_name"] = endpoint.KubernetesAgentDetails.HelmReleaseName
		attributes["agent_kubernetes_namespace"] = endpoint.KubernetesAgentDetails.KubernetesNamespace
	}
	if err := setAttributes(d, attributes); err != nil {
		return err
	}

	previous := map[string]interface{}{}
	for _, name := range deploymentTargetLists {
		previous[name] = d.Get(name)
	}
	if err := setAttributes(d, map[string]interface{}{
		"environments": keepOrderOfEqualSet(previous["environments"], deploymentTarget.EnvironmentIDs),
		"roles":        keepOrderOfEqualSet(previous["roles"], deploymentTarget.Roles),
		"tenants":      keepOrderOfEqualSet(previous["tenants"], deploymentTarget.TenantIDs),
		"tenant_tags":  keepOrderOfEqualSet(previous["tenant_tags"], deploymentTarget.TenantTags),
	}); err != nil {
		return err
	}

	// An import can name the machine in another case; the ID is spelled as Octopus answers it.
	d.SetId(deploymentTarget.GetID())
	return nil
}
