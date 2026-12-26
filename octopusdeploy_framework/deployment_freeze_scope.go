package octopusdeploy_framework

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	// freezeMaxWrites limits how often a change to a freeze is sent.
	freezeMaxWrites = 20
	// freezeSettleTime is how long an overlapping write of another client can take to show up.
	freezeSettleTime = 500 * time.Millisecond
	// freezeContendedSettleTime applies when another client is known to change the same freeze.
	freezeContendedSettleTime = 2 * time.Second
	// freezeConnectTime is how long to wait until this run has connected a tenant, or removed the scope of a disconnected one.
	freezeConnectTime = 5 * time.Second
)

// freezeChange is a change to a part of a freeze.
type freezeChange struct {
	edit func(freeze *deploymentFreezeDocument)
	// written is called after a successful write, before another resource of this run can write the freeze.
	written func()
	// holds tells whether a freeze that was read later still has the change.
	holds func(freeze *deploymentFreezeDocument) bool
	// ids are the IDs that the change adds to the freeze.
	ids []string
	// connectTime replaces freezeConnectTime.
	connectTime time.Duration
}

// changeDeploymentFreeze changes a part of a freeze and makes sure that the change stays there. Every write replaces the
// whole freeze. When another client writes it at the same time, such as another Terraform run or the portal, Octopus refuses
// one of the writes, or the last one silently removes the change of the other. internal.Mutex only covers this process.
//
// The freeze that is returned with an error is the last one that was read, if any.
func changeDeploymentFreeze(ctx context.Context, octopus *client.Client, id string, change freezeChange) (*deploymentFreezeDocument, error) {
	contended, started := false, time.Now()
	for attempt := 1; ; attempt++ {
		freeze, err := writeFreezeChange(octopus, id, change)
		if isDisconnectedTenantScope(err) && attempt < freezeMaxWrites && time.Since(started) < cmp.Or(change.connectTime, freezeConnectTime) && waitFor(ctx, variableSetBackoff(attempt)) {
			continue
		}
		if err != nil {
			if attempt == freezeMaxWrites || ctx.Err() != nil || !isFreezeConflict(err, change.ids) {
				return freeze, err
			}
			contended = true
			tflog.Info(ctx, fmt.Sprintf("another client changed the deployment freeze %s, trying again: %s", id, err))
			waitFor(ctx, variableSetBackoff(attempt))
			continue
		}

		// Wait without the mutex, so that the other scopes of this run are written in the meantime.
		held := freezeChangeStays(ctx, octopus, id, change, freezeSettleTime)
		if held && contended {
			held = freezeChangeStays(ctx, octopus, id, change, freezeContendedSettleTime)
		}
		if held {
			return freeze, nil
		}
		if attempt == freezeMaxWrites || ctx.Err() != nil {
			return freeze, fmt.Errorf("another client keeps overwriting the deployment freeze %s: the change was written and was gone again", id)
		}
		contended = true
		tflog.Warn(ctx, fmt.Sprintf("another client overwrote the deployment freeze %s, writing the change again", id))
	}
}

func writeFreezeChange(octopus *client.Client, id string, change freezeChange) (*deploymentFreezeDocument, error) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	freeze, err := getDeploymentFreeze(octopus, id)
	if err != nil {
		return nil, err
	}
	change.edit(freeze)
	if _, err := updateDeploymentFreeze(octopus, freeze, freeze); err != nil {
		return freeze, err
	}
	change.written()
	return freeze, nil
}

// freezeChangeStays reads the freeze again after a while. When that fails, the write itself still succeeded.
func freezeChangeStays(ctx context.Context, octopus *client.Client, id string, change freezeChange, settle time.Duration) bool {
	waitFor(ctx, settle)
	freeze, err := getDeploymentFreeze(octopus, id)
	if err != nil {
		tflog.Warn(ctx, fmt.Sprintf("cannot check whether the deployment freeze %s still holds the change: %s", id, err))
		return true
	}
	return change.holds(freeze)
}

// isFreezeConflict tells whether a write failed because the freeze changed after it was read. This also happens when Octopus
// deletes something that another scope refers to. ids are those of the change, for which the same message is a real error.
func isFreezeConflict(err error, ids []string) bool {
	message := strings.ToLower(err.Error())
	if errors.IsTransientFailure(err) || strings.Contains(message, "submitted data was out of date") {
		return true
	}
	return strings.Contains(message, "do not exist") && !slices.ContainsFunc(ids, func(id string) bool {
		return strings.Contains(message, `"`+strings.ToLower(id)+`"`)
	})
}

// isDisconnectedTenantScope tells whether Octopus refused a write because a tenant in the freeze is not connected to the project in
// the environment. Octopus checks all tenant scopes in every write, also those that were there before.
func isDisconnectedTenantScope(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Invalid tenant-project-environment combinations")
}

// explainFreezeRefusal says what to do about the errors that every kind of scope can get.
func explainFreezeRefusal(freezeID string, freeze *deploymentFreezeDocument, err error) error {
	switch {
	case errors.IsNotFound(err):
		return fmt.Errorf("the deployment freeze %s does not exist. If it was deleted after the plan was made, plan again.\n\n%w", freezeID, err)
	case isEndedDeploymentFreeze(err):
		return fmt.Errorf("the deployment freeze %q (%s) has ended and blocks nothing, and Octopus refuses every change to it. "+
			"Give it a new end, or remove the freeze and its scopes.\n\n%w", freeze.Name, freezeID, err)
	case isDisconnectedTenantScope(err):
		return fmt.Errorf("Octopus refuses every change to the deployment freeze %q (%s) that leaves a scope for a tenant that is not connected to the project in the environment. "+
			"Connect the tenants below, or remove their scopes from the freeze. When this configuration connects them, use the tenant_id of the octopusdeploy_tenant_project "+
			"in the scope, so that Terraform keeps the order.\n\n%w", freeze.Name, freezeID, err)
	}
	return err
}

// freezeScopeKey takes the ID of the project, or for a tenant scope those of the tenant, project and environment.
func freezeScopeKey(freezeID string, scopeID string) string {
	return strings.ToLower(freezeID + ":" + scopeID)
}

// projectFreezeScope finds the environments of a project. Octopus accepts an ID in any case and answers its own spelling.
func projectFreezeScope(freeze *deploymentFreezeDocument, projectID string) (heldID string, environmentIDs []string, found bool) {
	for id, environments := range freeze.ProjectEnvironmentScope {
		if strings.EqualFold(id, projectID) {
			return id, environments, true
		}
	}
	return "", nil, false
}

func removeProjectFreezeScope(freeze *deploymentFreezeDocument, projectID string) {
	if id, _, found := projectFreezeScope(freeze, projectID); found {
		delete(freeze.ProjectEnvironmentScope, id)
	}
}

func sameIDs(one []string, other []string) bool {
	return len(withoutFold(one, other)) == 0 && len(withoutFold(other, one)) == 0
}

// writeProjectScope gives a project its environments. previousID is the project that the scope was for until now.
func (d *deploymentFreezeProjectResource) writeProjectScope(ctx context.Context, freezeID, projectID, previousID string, environmentIDs []string) error {
	freeze, err := changeDeploymentFreeze(ctx, d.Client, freezeID, freezeChange{
		edit: func(freeze *deploymentFreezeDocument) {
			if previousID != "" {
				d.releaseProjectScope(freeze, previousID)
			}
			removeProjectFreezeScope(freeze, projectID)
			if freeze.ProjectEnvironmentScope == nil {
				freeze.ProjectEnvironmentScope = map[string][]string{}
			}
			freeze.ProjectEnvironmentScope[projectID] = environmentIDs
		},
		written: func() { d.freezeScopeWrites.Store(freezeScopeKey(freezeID, projectID), true) },
		holds: func(freeze *deploymentFreezeDocument) bool {
			_, held, _ := projectFreezeScope(freeze, projectID)
			return sameIDs(held, environmentIDs)
		},
		ids: append([]string{projectID}, environmentIDs...),
	})
	return explainFreezeRefusal(freezeID, freeze, err)
}

// releaseProjectScope removes the scope of a project, unless another resource of this run has written it. Terraform does not
// order the resources of one freeze, so a renamed resource, or the elements of count when one is removed, would otherwise
// remove a scope that was just written.
func (d *deploymentFreezeProjectResource) releaseProjectScope(freeze *deploymentFreezeDocument, projectID string) {
	if _, written := d.freezeScopeWrites.Load(freezeScopeKey(freeze.ID, projectID)); !written {
		removeProjectFreezeScope(freeze, projectID)
	}
}

// claimProjectScope refuses a second resource that gives a project other environments. A freeze holds only one of them, so the
// environments of the other one would not be frozen.
func (d *deploymentFreezeProjectResource) claimProjectScope(freezeID, projectID string, environmentIDs []string) error {
	var members []string
	for _, id := range environmentIDs {
		members = append(members, strings.ToLower(id))
	}
	slices.Sort(members)
	environments := strings.Join(slices.Compact(members), ",")
	if claimed, found := d.freezeScopeClaims.LoadOrStore(freezeScopeKey(freezeID, projectID), environments); found && claimed != environments {
		return fmt.Errorf("another resource gives project %s other environments in the deployment freeze %s. "+
			"A freeze has one scope for each project, so list all of its environments in one resource", projectID, freezeID)
	}
	return nil
}

// warnAboutRemovedDuplicate finds two resources for one scope, of which one is removed and the other one has no changes. The
// scope is then removed, because the apply only sees the resource that changes. Terraform plans them in any order.
func (c *Config) warnAboutRemovedDuplicate(freezeID, scopeID string, keeps bool) diag.Diagnostics {
	var diags diag.Diagnostics
	type planned struct {
		scope string
		keeps bool
	}
	c.freezeScopePlans.Store(planned{freezeScopeKey(freezeID, scopeID), keeps}, true)
	if _, found := c.freezeScopePlans.Load(planned{freezeScopeKey(freezeID, scopeID), !keeps}); found {
		diags.AddWarning("The scope will be removed from the deployment freeze", fmt.Sprintf("Two resources manage the scope of %s in the deployment freeze %s. "+
			"This apply destroys one of them, and with it the scope, which then no longer blocks deployments. Apply again to restore it, or remove the resource with a removed block that does not destroy it.", scopeID, freezeID))
	}
	return diags
}

// warnAboutReplacedScope names the environments that are no longer frozen because this resource takes over the scope.
func (d *deploymentFreezeProjectResource) warnAboutReplacedScope(freezeID, projectID string, environmentIDs []string) diag.Diagnostics {
	var diags diag.Diagnostics
	freeze, err := getDeploymentFreeze(d.Client, freezeID)
	if err != nil {
		return nil // the apply reports it
	}
	_, held, _ := projectFreezeScope(freeze, projectID)
	if lost := withoutFold(held, environmentIDs); len(lost) > 0 {
		diags.AddAttributeWarning(path.Root("environment_ids"), "Environments will no longer be frozen",
			fmt.Sprintf("The deployment freeze %q (%s) already has a scope for project %s. This resource replaces it, and then the freeze no longer blocks deployments to %s. "+
				"Add them to environment_ids to keep them, or import the scope.", freeze.Name, freezeID, projectID, strings.Join(lost, ", ")))
	}
	return diags
}

// warnAboutOtherSpace finds environments that are not in the space of the project. Octopus stores them, and they block nothing.
// An entity can only be looked up within a space, so this compares what is in the space of the provider.
func (d *deploymentFreezeProjectResource) warnAboutOtherSpace(projectID string, environmentIDs []string) diag.Diagnostics {
	var diags diag.Diagnostics
	projectHere, known := d.isInProviderSpace("projects", projectID)
	if !known {
		return nil
	}
	var elsewhere []string
	for _, id := range environmentIDs {
		if here, known := d.isInProviderSpace("environments", id); known && here != projectHere {
			elsewhere = append(elsewhere, id)
		}
	}
	if len(elsewhere) > 0 {
		diags.AddAttributeWarning(path.Root("environment_ids"), "The deployment freeze may not block these environments",
			fmt.Sprintf("Octopus does not find %s in the same space as project %s. A project is only deployed to environments of its own space, so the freeze blocks nothing there. "+
				"This warning is also shown when the user of the provider cannot view one of them.", strings.Join(elsewhere, ", "), projectID))
	}
	return diags
}

func (d *deploymentFreezeProjectResource) isInProviderSpace(collection, id string) (here bool, known bool) {
	_, err := newclient.Get[struct{ ID string }](d.Client.HttpSession(), fmt.Sprintf("/api/%s/%s/%s", url.PathEscape(d.Client.GetSpaceID()), collection, url.PathEscape(id)))
	return err == nil, err == nil || errors.IsNotFound(err)
}
