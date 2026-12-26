package octopusdeploy

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The default worker pool decides where the steps of a cloud region run. Without one they
// run on the default worker pool of the space, which is the Octopus Server itself unless
// that pool has workers. Octopus stores any text as the pool.

var workerPoolIDPattern = regexp.MustCompile(`(?i)^WorkerPools-[1-9][0-9]*$`)

// validateTargetWorkerPoolID refuses what can never be the ID of a worker pool. Octopus
// treats a blank text as no pool, and fails every step for the others, also for an ID with
// white space around it. An empty text means no pool.
func validateTargetWorkerPoolID(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok || text == "" || workerPoolIDPattern.MatchString(text) {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Error,
		Summary:       "The value is not the ID of a worker pool",
		Detail:        fmt.Sprintf("Octopus would store %q, but then steps fail, or run on the default worker pool of the space if the value is blank. Use an ID such as WorkerPools-1, without white space. The name of a worker pool does not work.", text),
		AttributePath: path,
	}}
}

// keepUnnamedCloudRegionValues replaces what the configuration does not name with what
// Octopus holds now.
func keepUnnamedCloudRegionValues(d *schema.ResourceData, target *machines.DeploymentTarget, current *machines.DeploymentTarget) error {
	held, err := internal.AsEndpoint[*machines.CloudRegionEndpoint](current.GetID(), current.Endpoint)
	if err != nil {
		return err
	}
	config := d.GetRawConfig()
	keepUnnamedTargetValues(config, target, current)

	// The plan shows that it removes a pool, unless the pool was set after the plan. The
	// next plan shows it then.
	known, _ := d.GetChange("default_worker_pool_id")
	if configuredValue(config, "default_worker_pool_id").IsNull() && known.(string) == "" {
		target.Endpoint.(*machines.CloudRegionEndpoint).DefaultWorkerPoolID = held.DefaultWorkerPoolID
	}
	return nil
}

// checkCloudRegionDeploymentTarget repeats the checks of the plan with the values that are
// only known now, corrects the ID of the worker pool, and returns what Octopus stores but
// cannot use.
func checkCloudRegionDeploymentTarget(client *client.Client, d *schema.ResourceData, target *machines.DeploymentTarget) (diag.Diagnostics, error) {
	if err := checkConfiguredTenantedMode(d.GetRawConfig(), target); err != nil {
		return nil, err
	}

	endpoint := target.Endpoint.(*machines.CloudRegionEndpoint)
	workerPoolID, warnings := resolveDefaultWorkerPool(client, target.SpaceID, endpoint.DefaultWorkerPoolID)
	endpoint.DefaultWorkerPoolID = workerPoolID
	return warnings, nil
}

// warnAboutRemovedWorkerPool reports an update after which steps run somewhere else.
func warnAboutRemovedWorkerPool(target *machines.DeploymentTarget, current *machines.DeploymentTarget) diag.Diagnostics {
	held := current.Endpoint.(*machines.CloudRegionEndpoint).DefaultWorkerPoolID
	if strings.TrimSpace(held) == "" || target.Endpoint.(*machines.CloudRegionEndpoint).DefaultWorkerPoolID != "" {
		return nil
	}
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  "The deployment target no longer has a worker pool",
		Detail:   fmt.Sprintf("Steps for %q ran on the worker pool %s. They now run on the default worker pool of the space, which is the Octopus Server itself when that pool has no workers.", target.Name, held),
	}}
}

func importCloudRegionDeploymentTarget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "MachineId", "Machines-1")
}
