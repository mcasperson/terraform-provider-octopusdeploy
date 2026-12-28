package octopusdeploy

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The Kubernetes cluster deployment target is the one target of the family whose
// endpoint the configuration writes with a cluster URL and a namespace. Octopus
// trims the URL, the namespace, the cluster certificate and the container image as it
// stores them, validates the namespace against a lowercase label pattern, and answers
// the lists in an order of its own, so the plan has to see the same value the
// configuration wrote or every apply leaves a permanent difference behind.

// kubernetesNamespacePattern mirrors the namespaceRegex of the KubernetesEndpointValidator
// of Octopus, which refuses a namespace that is not a lowercase RFC 1123 label.
var kubernetesNamespacePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// validateClusterURL mirrors the only URL check of Octopus, which requires an absolute
// URI ("The cluster URL must be a valid URL e.g. https://mycluster"), and refuses a URL
// that carries credentials. Octopus stores the URL verbatim once it trims it, so a
// user name or password in the URL would end up in the Terraform state and in the
// portal for no reason: a Kubernetes cluster authenticates with the account or
// certificate the endpoint names, never with credentials in the URL.
func validateClusterURL(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The cluster URL must be a valid URL, such as https://mycluster",
			Detail:        "Octopus refuses an empty cluster URL with \"The cluster URL must be a valid URL\".",
			AttributePath: path,
		}}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The cluster URL must be an absolute URL, such as https://mycluster",
			Detail:        fmt.Sprintf("Octopus stores the cluster URL with %q only once it is an absolute URI with a scheme and a host; %q is refused with \"The cluster URL must be a valid URL e.g. https://mycluster\".", trimmed, trimmed),
			AttributePath: path,
		}}
	}
	if parsed.User != nil {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "A cluster URL must not carry credentials",
			Detail:        fmt.Sprintf("Octopus stores %q verbatim and answers it back, so a user name or password in the URL would end up in the Terraform state. Authenticate the cluster with the account or certificate of the endpoint instead.", trimmed),
			AttributePath: path,
		}}
	}
	return nil
}

// normalizeClusterURL answers the way Octopus stores a cluster URL: trimmed, and
// re-serialised the way the Go client sends it. Octopus itself only trims, so two
// spellings that normalise equal are the same stored value.
func normalizeClusterURL(text string) string {
	trimmed := strings.TrimSpace(text)
	if parsed, err := url.Parse(trimmed); err == nil {
		return parsed.String()
	}
	return trimmed
}

// suppressClusterURLDifference compares two cluster URLs the way Octopus stores them, so
// the white space a configuration writes around the URL is answered as the value the
// terminal stored.
func suppressClusterURLDifference(_, old, new string, _ *schema.ResourceData) bool {
	return normalizeClusterURL(old) == normalizeClusterURL(new)
}

// validateKubernetesNamespace mirrors the namespace check of Octopus: an empty namespace
// is allowed, and anything else has to be a lowercase alphanumeric label, starting and
// ending with an alphanumeric character. Octopus trims the namespace before it checks
// it, so a padded value is checked trimmed.
func validateKubernetesNamespace(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || kubernetesNamespacePattern.MatchString(trimmed) {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Error,
		Summary:       "Namespace must consist of lower case alphanumeric characters or '-', and must start and end with an alphanumeric character.",
		Detail:        fmt.Sprintf("Octopus refuses %q with that message; it stores the namespace trimmed, so surrounding white space is ignored but the rest has to be a lowercase label.", trimmed),
		AttributePath: path,
	}}
}

// suppressKubernetesNamespaceDifference compares two namespaces the way Octopus stores
// them: trimmed.
func suppressKubernetesNamespaceDifference(_, old, new string, _ *schema.ResourceData) bool {
	return strings.TrimSpace(old) == strings.TrimSpace(new)
}

// checkKubernetesClusterDeploymentTarget repeats the checks of the plan with the values
// that are only known now, corrects the ID of the worker pool to the spelling Octopus
// writes, and returns what Octopus stores but cannot use.
func checkKubernetesClusterDeploymentTarget(client *client.Client, d *schema.ResourceData, target *machines.DeploymentTarget) (diag.Diagnostics, error) {
	if err := checkConfiguredTenantedMode(d.GetRawConfig(), target); err != nil {
		return nil, err
	}
	if endpoint, ok := target.Endpoint.(*machines.KubernetesEndpoint); ok {
		workerPoolID, warnings := resolveDefaultWorkerPool(client, target.SpaceID, endpoint.DefaultWorkerPoolID)
		endpoint.DefaultWorkerPoolID = workerPoolID
		return warnings, nil
	}
	return nil, nil
}

// keepUnnamedKubernetesClusterValues replaces what the configuration does not name with
// what Octopus holds now. A write replaces the whole target, and the state is as old as
// the plan: a target that was disabled or limited to tenants since would be opened again.
func keepUnnamedKubernetesClusterValues(d *schema.ResourceData, target *machines.DeploymentTarget, current *machines.DeploymentTarget) error {
	held, err := internal.AsEndpoint[*machines.KubernetesEndpoint](current.GetID(), current.Endpoint)
	if err != nil {
		return err
	}
	config := d.GetRawConfig()
	keepUnnamedTargetValues(config, target, current)

	// The plan shows that it removes a pool, unless the pool was set after the plan. The
	// next plan shows it then.
	known, _ := d.GetChange("default_worker_pool_id")
	if configuredValue(config, "default_worker_pool_id").IsNull() && known.(string) == "" {
		target.Endpoint.(*machines.KubernetesEndpoint).DefaultWorkerPoolID = held.DefaultWorkerPoolID
	}
	return nil
}

// warnAboutRemovedWorkerPool reports an update after which steps run somewhere else.
func warnAboutRemovedKubernetesWorkerPool(target *machines.DeploymentTarget, current *machines.DeploymentTarget) diag.Diagnostics {
	held, heldOK := current.Endpoint.(*machines.KubernetesEndpoint)
	endpoint, endpointOK := target.Endpoint.(*machines.KubernetesEndpoint)
	if !heldOK || !endpointOK {
		return nil
	}
	if strings.TrimSpace(held.DefaultWorkerPoolID) == "" || endpoint.DefaultWorkerPoolID != "" {
		return nil
	}
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  "The deployment target no longer has a worker pool",
		Detail:   fmt.Sprintf("Steps for %q ran on the worker pool %s. They now run on the default worker pool of the space, which is the Octopus Server itself when that pool has no workers.", target.Name, held.DefaultWorkerPoolID),
	}}
}

func importKubernetesClusterDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}
