package octopusdeploy

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const maximumWorkerPoolName = 50

// validateWorkerPoolName refuses what Octopus refuses. A replacement deletes the old pool
// before Octopus sees the name of the new one.
func validateWorkerPoolName(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	name, problem := strings.TrimSpace(text), ""
	switch {
	case name == "":
		problem = "must not be blank"
	case strings.EqualFold(name, "all"):
		problem = "must not be \"all\""
	case len(utf16.Encode([]rune(name))) > maximumWorkerPoolName:
		problem = fmt.Sprintf("must not have more than %d characters", maximumWorkerPoolName)
	case strings.ContainsAny(name, "/{}\x00"):
		problem = "must not contain a slash or a brace"
	case strings.Contains(name, ".") && strings.Trim(name, ". \t\r\n") == "":
		problem = "must not only have dots"
	}
	if problem == "" {
		return nil
	}
	return diag.Diagnostics{{Severity: diag.Error, Summary: "The name of a worker pool " + problem, AttributePath: path}}
}

// validateWorkerType leaves the list of images to Octopus, which gets it from Octopus Cloud and
// changes it without a new version of the provider.
func validateWorkerType(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && (text == "" || strings.TrimSpace(text) != text) {
		return diag.Diagnostics{{Severity: diag.Error, Summary: "The worker_type must not be blank or have white space around it", AttributePath: path}}
	}
	return nil
}

func getDynamicWorkerTypes(client *client.Client, spaceID string) ([]*workerpools.DynamicWorkerPoolType, error) {
	path := fmt.Sprintf("/api/%s/workerpools/dynamicworkertypes", url.PathEscape(workerPoolSpace(client, spaceID)))
	types, err := newclient.Get[workerpools.DynamicWorkerPoolTypes](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}
	return types.WorkerTypes, nil
}

func planDynamicWorkerPool(_ context.Context, d *schema.ResourceDiff, m interface{}) error {
	client, ok := m.(*client.Client)
	if !ok || client == nil {
		return nil
	}
	if err := refuseSecondDefaultWorkerPool(d, client); err != nil {
		return err
	}

	config := d.GetRawConfig()
	workerType, space := configuredValue(config, "worker_type"), configuredValue(config, "space_id")
	if workerType.IsNull() || !workerType.IsKnown() || !space.IsKnown() {
		return nil
	}
	spaceID := d.Get("space_id").(string)
	moves := movesToAnotherSpace(d)
	if d.Id() != "" && !moves && !d.HasChange("worker_type") {
		// Octopus lets a pool keep an image that it no longer offers.
		return nil
	}

	// A replacement deletes the old pool first, so the new one must be possible.
	if moves {
		if _, err := spaces.GetByID(client, spaceID); errors.IsNotFound(err) {
			return fmt.Errorf("a new space_id replaces the worker pool %s, but Octopus holds no space %q", d.Id(), spaceID)
		}
	}
	types, err := getDynamicWorkerTypes(client, spaceID)
	if err != nil {
		// Octopus checks the image again when it stores the pool.
		return nil
	}
	return checkWorkerType(types, workerType.AsString())
}

func checkWorkerType(types []*workerpools.DynamicWorkerPoolType, workerType string) error {
	if len(types) == 0 {
		return fmt.Errorf("Octopus offers no images for dynamic workers, so it refuses the worker_type %q: dynamic worker pools only exist in Octopus Cloud, or the service that provides the workers can't be reached at the moment. Use octopusdeploy_static_worker_pool on a self-hosted server. To destroy other resources anyway, use terraform destroy -refresh=false", workerType)
	}
	names := make([]string, 0, len(types))
	for _, offered := range types {
		if offered.Type == workerType {
			return nil
		}
		names = append(names, offered.Type)
	}
	return fmt.Errorf("Octopus does not offer the worker_type %q. It offers: %s", workerType, strings.Join(names, ", "))
}

// warnAboutDeprecatedWorkerType tells when steps on the pool are going to fail.
func warnAboutDeprecatedWorkerType(types []*workerpools.DynamicWorkerPoolType, workerType string, now time.Time) diag.Diagnostics {
	for _, offered := range types {
		if offered.Type != workerType || offered.DeprecationDateUtc == nil || offered.DeprecationDateUtc.After(now) {
			continue
		}
		detail := fmt.Sprintf("Octopus is going to remove %s. Steps on this worker pool fail from then on.", workerType)
		if offered.EndOfLifeDateUtc != nil {
			detail = fmt.Sprintf("Octopus removes %s on %s. Steps on this worker pool fail from then on.", workerType, offered.EndOfLifeDateUtc.Format(time.DateOnly))
		}
		return diag.Diagnostics{{Severity: diag.Warning, Summary: "The worker image is deprecated", Detail: detail}}
	}
	return nil
}

func deprecatedWorkerTypeWarnings(client *client.Client, pool *workerpools.DynamicWorkerPool) diag.Diagnostics {
	types, err := getDynamicWorkerTypes(client, pool.SpaceID)
	if err != nil {
		return nil
	}
	return warnAboutDeprecatedWorkerType(types, pool.WorkerType, time.Now())
}

var importedWorkerPoolID = regexp.MustCompile(`(?i)^([^:]+:)?WorkerPools-[0-9]+$`)

func importDynamicWorkerPool(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	if !importedWorkerPoolID.MatchString(d.Id()) {
		return nil, fmt.Errorf("incorrect import identifier %q: expected the ID of a worker pool, such as WorkerPools-1, or Spaces-2:WorkerPools-1", d.Id())
	}
	return importFromSpace(d, "WorkerPoolId", "WorkerPools-1")
}
