package octopusdeploy

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The guards in this file fit dynamic and static worker pools, which share one collection
// and one default. Every step that names no worker pool runs on the default one.

// How long a write waits for another resource of the same run. Terraform does not order the
// two pools between which the default moves, nor the create and the destroy of a renamed resource.
var (
	workerPoolAttempts = 10
	workerPoolDelay    = time.Second
)

const (
	workerPoolMustStayDefault = "There must be a default worker pool"
	workerPoolDefaultDelete   = "default worker pool cannot be deleted"
	workerPoolNameTaken       = "A worker pool with this name already exists"
)

// writeWorkerPool sends a write that Octopus can refuse until another resource of the same run
// has been written. Octopus does not notice that two writes overlap, and two pools that become
// the default at the same moment both stay it, so there is one write at a time for a space.
func writeWorkerPool(ctx context.Context, client *client.Client, spaceID string, write func() error) error {
	key := "worker-pools-" + strings.ToLower(workerPoolSpace(client, spaceID))
	for attempt := 1; ; attempt++ {
		err := func() error {
			internal.KeyedMutex.Lock(key)
			defer internal.KeyedMutex.Unlock(key)
			return write()
		}()
		if err == nil || !waitsForAnotherWorkerPool(err) {
			return err
		}
		if attempt >= workerPoolAttempts || ctx.Err() != nil {
			return explainWorkerPoolRefusal(client, spaceID, err)
		}
		log.Printf("[INFO] waiting for another worker pool: %s", err)
		select {
		case <-ctx.Done():
			return err
		case <-time.After(workerPoolDelay):
		}
	}
}

func waitsForAnotherWorkerPool(err error) bool {
	for _, message := range []string{workerPoolMustStayDefault, workerPoolDefaultDelete, workerPoolNameTaken} {
		if strings.Contains(err.Error(), message) {
			return true
		}
	}
	return false
}

func explainWorkerPoolRefusal(client *client.Client, spaceID string, refusal error) error {
	if strings.Contains(refusal.Error(), workerPoolNameTaken) {
		return refusal
	}

	advice := "A space always needs a default worker pool, because steps that name no pool run on it. Make another pool the default first, with is_default = true or in Octopus, and apply again. If the pool goes away together with its space, remove it from the state with terraform state rm."
	var defaults []string
	if pools, err := workerpools.Get(client, spaceID, workerpools.WorkerPoolsQuery{Take: 1000}); err == nil {
		for _, pool := range pools.Items {
			if pool.GetIsDefault() {
				defaults = append(defaults, fmt.Sprintf("%s (%s)", pool.GetName(), pool.GetID()))
			}
		}
	}
	if len(defaults) > 1 {
		advice = fmt.Sprintf("Octopus holds more than one default worker pool: %s. It keeps all of them until a pool that is not one of these becomes the default. Do that first, and then make the right pool the default again.", strings.Join(defaults, ", "))
	}
	return fmt.Errorf("%w\n\n%s", refusal, advice)
}

// deleteWorkerPool accepts a pool that is already gone.
func deleteWorkerPool(ctx context.Context, client *client.Client, spaceID string, id string) error {
	return writeWorkerPool(ctx, client, spaceID, func() error {
		if err := workerpools.DeleteByID(client, spaceID, id); err != nil && !errors.IsNotFound(err) {
			return err
		}
		return nil
	})
}

func workerPoolSpace(client *client.Client, spaceID string) string {
	if spaceID == "" {
		return client.GetSpaceID()
	}
	return spaceID
}

// The name of the pool that the configuration makes the default, for each run and space.
var defaultWorkerPoolClaims sync.Map

type defaultWorkerPoolKey struct {
	client  *client.Client
	spaceID string
}

// refuseSecondDefaultWorkerPool refuses a configuration with two default pools in one space.
// Octopus keeps one, so each apply would move the default, and with it where steps run.
func refuseSecondDefaultWorkerPool(d *schema.ResourceDiff, client *client.Client) error {
	config := d.GetRawConfig()
	name, isDefault, space := configuredValue(config, "name"), configuredValue(config, "is_default"), configuredValue(config, "space_id")
	if name.IsNull() || !name.IsKnown() || isDefault.IsNull() || !isDefault.IsKnown() || !space.IsKnown() || isDefault.False() {
		return nil
	}
	spaceID := ""
	if !space.IsNull() {
		spaceID = space.AsString()
	}

	key := defaultWorkerPoolKey{client, strings.ToLower(workerPoolSpace(client, spaceID))}
	poolName := strings.TrimSpace(name.AsString())
	if first, claimed := defaultWorkerPoolClaims.LoadOrStore(key, poolName); claimed && !strings.EqualFold(first.(string), poolName) {
		return fmt.Errorf("the worker pools %q and %q of one space both have is_default = true: Octopus keeps one default, so every apply would move it, and with it where steps without a worker pool run", first, poolName)
	}
	return nil
}

// planStaticWorkerPool refuses a replacement into a space Octopus does not hold before
// the old pool is deleted, and a second default in one space.
func planStaticWorkerPool(_ context.Context, d *schema.ResourceDiff, m interface{}) error {
	client, ok := m.(*client.Client)
	if !ok || client == nil {
		return nil
	}
	if err := refuseSecondDefaultWorkerPool(d, client); err != nil {
		return err
	}
	if !movesToAnotherSpace(d) {
		return nil
	}
	spaceID := d.Get("space_id").(string)
	if _, err := spaces.GetByID(client, spaceID); errors.IsNotFound(err) {
		return fmt.Errorf("a new space_id replaces the worker pool %s, but Octopus holds no space %q", d.Id(), spaceID)
	}
	return nil
}
